/*
 * This Source Code Form is subject to the terms of the Mozilla Public
 * License, v. 2.0. If a copy of the MPL was not distributed with this
 * file, You can obtain one at https://mozilla.org/MPL/2.0/.
 */
package io.mosip.esignet.advice;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.nimbusds.jose.JOSEException;
import com.nimbusds.jose.JWSHeader;
import com.nimbusds.jose.JWSVerifier;
import com.nimbusds.jose.crypto.ECDSAVerifier;
import com.nimbusds.jose.crypto.RSASSAVerifier;
import com.nimbusds.jose.jwk.ECKey;
import com.nimbusds.jose.jwk.JWK;
import com.nimbusds.jose.jwk.RSAKey;
import com.nimbusds.jose.proc.SecurityContext;
import com.nimbusds.jwt.JWTClaimsSet;
import com.nimbusds.jwt.SignedJWT;
import com.nimbusds.jwt.proc.DefaultJWTClaimsVerifier;
import io.mosip.esignet.core.constants.Constants;
import io.mosip.esignet.core.constants.ErrorConstants;
import io.mosip.esignet.core.exception.DpopNotAuthenticatedException;
import io.mosip.esignet.core.exception.EsignetException;
import io.mosip.esignet.core.exception.InvalidDpopHeaderException;
import io.mosip.esignet.core.exception.InvalidRequestException;
import io.mosip.esignet.core.exception.NotAuthenticatedException;
import io.mosip.esignet.core.util.IdentityProviderUtil;
import io.mosip.esignet.services.CacheUtilService;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.stereotype.Component;
import org.springframework.web.filter.OncePerRequestFilter;

import jakarta.servlet.FilterChain;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.web.util.UriComponentsBuilder;

import java.io.IOException;
import java.net.URI;
import java.text.ParseException;
import java.time.Instant;
import java.util.*;

@Slf4j
@Component
public class DpopValidationFilter extends OncePerRequestFilter {

    @Autowired
    private CacheUtilService cacheUtilService;

    @Autowired
    private ObjectMapper objectMapper;

    @Value("#{${mosip.esignet.dpop.header-filter.paths-to-validate}}")
    private List<String> pathsToValidate;

    @Value("${mosip.esignet.dpop.clock-skew:10}")
    private int maxClockSkewSeconds;

    @Value("${mosip.esignet.dpop.iat.max-age-seconds}")
    private int maxDPOPIatAgeSeconds;

    @Value("#{${mosip.esignet.discovery.key-values}}")
    private Map<String, Object> discoveryMap;

    /**
     * The same list is advertised as dpop_signing_alg_values_supported in both
     * the OpenID and the OAuth server metadata, so a proof signed with any
     * advertised algorithm is accepted.
     */
    @Value("#{${mosip.esignet.supported.dpop.signing.algorithms:{'RS256','PS256','ES256'}}}")
    private List<String> supportedDpopSigningAlgorithms;

    private static final Set<String> REQUIRED_CLAIMS = Set.of("htm", "htu", "iat", "jti");

    private static final String ALGO_SHA_256 = "SHA-256";

    private static final String DPOP_PREFIX = "DPoP ";
    private static final String BEARER_PREFIX = "Bearer ";

    private static final String AUTH_HEADER = "Authorization";

    private static final String CNF = "cnf";
    private static final String JKT = "jkt";

    private static final String HTU = "htu";
    private static final String HTM = "htm";

    private static final String PAR_ENDPOINT = "pushed_authorization_request_endpoint";
    private static final String TOKEN_ENDPOINT = "token_endpoint";
    private static final String USERINFO_ENDPOINT = "userinfo_endpoint";

    private enum OAUTH_ENDPOINT {
        PAR,
        TOKEN,
        USERINFO
    }

    @Override
    protected boolean shouldNotFilter(HttpServletRequest request) {
        final String path = request.getRequestURI();
        return !pathsToValidate.contains(path);
    }

    @Override
    protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain filterChain)
            throws IOException {
        String uri = request.getRequestURI();
        String lastSegment = uri.substring(uri.lastIndexOf("/")+1);

        OAUTH_ENDPOINT endpoint = switch (lastSegment) {
            case "par" -> OAUTH_ENDPOINT.PAR;
            case "token" -> OAUTH_ENDPOINT.TOKEN;
            default -> OAUTH_ENDPOINT.USERINFO;
        };

        try {
            if (OAUTH_ENDPOINT.USERINFO.equals(endpoint) && Collections.list(request.getHeaders(AUTH_HEADER)).size() > 1) {
                throw new InvalidRequestException();
            }

            Optional<String> dpopHeader = getDpopHeader(request);
            dpopHeader.ifPresentOrElse(
                    header -> validateDpopFlow(request, header, endpoint),
                    () -> {
                        if(OAUTH_ENDPOINT.USERINFO.equals(endpoint)) {
                            validateBearerUserinfo(request.getHeader(AUTH_HEADER));
                        }
                    }
            );
            filterChain.doFilter(request, response);
        } catch (InvalidDpopHeaderException ex) {
            log.error("Unexpected DPoP validation error", ex);
            setAuthErrorResponse(response, ErrorConstants.INVALID_DPOP_PROOF, ex.getMessage(), OAUTH_ENDPOINT.USERINFO.equals(endpoint));
        } catch (DpopNotAuthenticatedException ex) {
            response.setHeader("WWW-Authenticate", "DPoP error=\""+ErrorConstants.INVALID_AUTH_TOKEN+"\"");
            response.setStatus(HttpServletResponse.SC_UNAUTHORIZED);
        } catch (NotAuthenticatedException ex) {
            response.setHeader("WWW-Authenticate", "error=\""+ErrorConstants.INVALID_AUTH_TOKEN+"\"");
            response.setStatus(HttpServletResponse.SC_UNAUTHORIZED);
        } catch (InvalidRequestException ex) {
            response.setHeader("WWW-Authenticate", "error=\""+ErrorConstants.INVALID_REQUEST+"\"");
            response.setStatus(HttpServletResponse.SC_BAD_REQUEST);
        } catch (Exception ex) {
            log.error("Unexpected DPoP validation error", ex);
            setAuthErrorResponse(response, ErrorConstants.UNKNOWN_ERROR, ex.getMessage(), OAUTH_ENDPOINT.USERINFO.equals(endpoint));
        }
    }

    private Optional<String> getDpopHeader(HttpServletRequest request) {
        List<String> dpopHeaders = Collections.list(request.getHeaders(Constants.DPOP));
        if(dpopHeaders.isEmpty()) return Optional.empty();
        if(dpopHeaders.size() > 1) throw new InvalidDpopHeaderException();
        return Optional.of(dpopHeaders.getFirst());
    }

    private void validateDpopFlow(HttpServletRequest request, String dpopHeader, OAUTH_ENDPOINT endpoint) {
        SignedJWT jwt = parseAndValidateHeader(dpopHeader);
        JWTClaimsSet claims = getClaims(jwt);
        verifyClaimValues(claims, request, endpoint);
        replayCheck(claims);

        if (OAUTH_ENDPOINT.USERINFO.equals(endpoint)) {
            String authHeader = request.getHeader(AUTH_HEADER);
            validateDpopUserinfo(authHeader, claims, jwt.getHeader().getJWK());
        }
    }

    private boolean isDpopBoundAccessToken(String accessToken) {
        try {
            SignedJWT jwt = SignedJWT.parse(accessToken);
            Object cnf = jwt.getJWTClaimsSet().getClaim(CNF);
            return cnf != null;
        } catch (ParseException e) {
            log.error("Failed to parse accessToken: {}", accessToken);
            throw new NotAuthenticatedException();
        }
    }

    private void validateCnfClaim(JWK jwk, String accessToken) {
        try {
            String thumbprint = jwk.computeThumbprint().toString();
            SignedJWT jwt = SignedJWT.parse(accessToken);
            Map<String, Object> cnf = (Map<String, Object>) jwt.getJWTClaimsSet().getClaim(CNF);
            String jkt = (String) cnf.get(JKT);
            if(!thumbprint.equals(jkt)) throw new InvalidDpopHeaderException();
        } catch (Exception e) {
            log.error("cnf claim validation failed");
            throw new InvalidDpopHeaderException();
        }
    }

    private void setAuthErrorResponse(HttpServletResponse response, String error, String description, boolean isUserinfo) throws IOException {
        String headerValue = "DPoP error=\"%s\", error_description=\"%s\", algs=\"ES256 PS256\"".formatted(
                error, description
        );
        response.setHeader("WWW-Authenticate", headerValue);
        response.setStatus(HttpServletResponse.SC_BAD_REQUEST);
        if(!isUserinfo) {
            response.setContentType("application/json;charset=UTF-8");
            response.getWriter().write("{\"error\":\"%s\",\"error_description\":\"%s\"}".formatted(error, description));
        }
    }

    private SignedJWT parseAndValidateHeader(String dpopJwt) {
        try {
            SignedJWT jwt = SignedJWT.parse(dpopJwt);
            JWSHeader header = jwt.getHeader();

            if (header == null || header.getType() == null || !"dpop+jwt".equals(header.getType().toString())) {
                log.error("Invalid typ header: expected dpop+jwt");
                throw new InvalidDpopHeaderException();
            }

            String alg = header.getAlgorithm() != null ? header.getAlgorithm().getName() : null;
            if (alg == null || supportedDpopSigningAlgorithms == null || !supportedDpopSigningAlgorithms.contains(alg)) {
                log.error("Invalid or unsupported alg header");
                throw new InvalidDpopHeaderException();
            }

            JWK jwk = header.getJWK();
            if (jwk == null || jwk.isPrivate()) {
                log.error("Invalid jwk header");
                throw new InvalidDpopHeaderException();
            }
            verifySignature(jwt, jwk);
            return jwt;
        } catch (ParseException | IllegalArgumentException e) {
            log.error("Failed to parse DPoP JWT", e);
            throw new InvalidDpopHeaderException();
        }
    }

    private void verifySignature(SignedJWT jwt, JWK jwk) {
        try {
            JWSVerifier verifier = createVerifier(jwk);
            if (!jwt.verify(verifier)) {
                log.error("DPoP JWT signature verification failed");
                throw new InvalidDpopHeaderException();
            }
        } catch (JOSEException e) {
            log.error("DPoP signature verification error: {}", e.getMessage());
            throw new InvalidDpopHeaderException();
        }
    }

    private JWSVerifier createVerifier(JWK jwk) throws InvalidDpopHeaderException, JOSEException {
        switch (jwk.getKeyType().getValue()) {
            case "RSA":
                return new RSASSAVerifier(((RSAKey) jwk).toRSAPublicKey());
            case "EC":
                return new ECDSAVerifier((ECKey) jwk);
            default:
                log.error("Unsupported JWK key type: {}", jwk.getKeyType());
                throw new InvalidDpopHeaderException();
        }
    }

    private JWTClaimsSet getClaims(SignedJWT jwt) {
        try {
            return jwt.getJWTClaimsSet();
        } catch (ParseException e) {
            log.error("Failed to get JWT claims: ");
            throw new InvalidDpopHeaderException();
        }
    }

    private void verifyClaimValues(JWTClaimsSet claims, HttpServletRequest request, OAUTH_ENDPOINT endpoint) {
        try {
            String reqUri = switch (endpoint) {
                case PAR -> discoveryMap.get(PAR_ENDPOINT).toString();
                case TOKEN -> discoveryMap.get(TOKEN_ENDPOINT).toString();
                default -> discoveryMap.get(USERINFO_ENDPOINT).toString();
            };

            DefaultJWTClaimsVerifier<SecurityContext> claimsSetVerifier = new DefaultJWTClaimsVerifier<>(new JWTClaimsSet.Builder()
                    .claim(HTM, request.getMethod())
                    .build(), REQUIRED_CLAIMS);
            claimsSetVerifier.setMaxClockSkew(maxClockSkewSeconds);
            claimsSetVerifier.verify(claims, null);

            // htu claim validation
            String htuClaim = claims.getStringClaim(HTU);
            if (htuClaim == null) {
                log.error("Missing htu claim");
                throw new InvalidDpopHeaderException();
            }
            UriComponentsBuilder builder = UriComponentsBuilder.fromUri(new URI(htuClaim));
            builder.replaceQuery(null);
            builder.fragment(null);
            String htuWithoutQueryAndFragment = builder.build().toUriString();
            if (!reqUri.equals(htuWithoutQueryAndFragment)) {
                log.error("htu claim does not match request URI. Expected: {}, Actual: {}", reqUri, htuWithoutQueryAndFragment);
                throw new InvalidDpopHeaderException();
            }

            // iat claim validation
            Date iat = claims.getIssueTime();
            if (iat == null) {
                log.error("Missing iat claim");
                throw new InvalidDpopHeaderException();
            }
            if (iat.toInstant().isAfter(Instant.now().plusSeconds(maxClockSkewSeconds)) || iat.toInstant().isBefore(Instant.now().minusSeconds(maxDPOPIatAgeSeconds+maxClockSkewSeconds))) {
                log.error("iat claim is in the future or too far in the past");
                throw new InvalidDpopHeaderException();
            }

        } catch (Exception e) {
            log.error("DPOP jwt claim validation failed", e);
            throw new InvalidDpopHeaderException();
        }

    }

    private void replayCheck(JWTClaimsSet claims) {
        String jti = claims.getJWTID();
        if (jti == null || jti.isEmpty()) {
            log.error("Missing jti claim");
            throw new InvalidDpopHeaderException();
        }
        Date iatDate = claims.getIssueTime();
        Date expDate = claims.getExpirationTime();
        long iat = iatDate.toInstant().getEpochSecond();
        long acceptanceCloseSec = iat + maxDPOPIatAgeSeconds + maxClockSkewSeconds;

        if (expDate != null) {
            long exp = expDate.toInstant().getEpochSecond();
            acceptanceCloseSec = Math.min(acceptanceCloseSec, exp + maxClockSkewSeconds);
        }
        long dpopJtiTtlSeconds = Math.max(1L, acceptanceCloseSec - Instant.now().getEpochSecond());

        if (cacheUtilService.checkAndMarkJti(jti, dpopJtiTtlSeconds)) {
            log.error("Replay detected for jti: {}", jti);
            throw new InvalidDpopHeaderException();
        }
    }

    private void validateAthClaim(JWTClaimsSet claims, String accessToken) {
        try {
            String ath = claims.getStringClaim("ath");
            if (ath == null) {
                log.error("Missing ath claim");
                throw new InvalidDpopHeaderException();
            }
            String hash = IdentityProviderUtil.generateB64EncodedHash(ALGO_SHA_256,accessToken);
            if (!ath.equals(hash)) {
                log.error("ath claim does not match access token hash. Expected: {}, Actual: {}", hash, ath);
                throw new DpopNotAuthenticatedException();
            }
        } catch (InvalidDpopHeaderException ex) {
            throw ex;
        } catch (Exception ex) {
            log.error("Failed to compute access token hash: {}", ex.getMessage());
            throw new EsignetException(ErrorConstants.UNKNOWN_ERROR);
        }
    }

    public void validateBearerUserinfo(String authHeader) {
        if(authHeader == null) throw new NotAuthenticatedException();
        String[] parts = authHeader.split(" ");
        if(parts.length != 2) throw new NotAuthenticatedException();
        String accessToken = parts[1];
        if (isDpopBoundAccessToken(accessToken)) {
            throw new NotAuthenticatedException();
        }
        if (!authHeader.startsWith(BEARER_PREFIX)) {
            throw new NotAuthenticatedException();
        }
    }

    public void validateDpopUserinfo(String authHeader, JWTClaimsSet dpopClaims, JWK jwk) {
        if (authHeader == null || !authHeader.startsWith(DPOP_PREFIX)) {
            throw new DpopNotAuthenticatedException();
        }
        String accessToken = authHeader.substring(DPOP_PREFIX.length());
        validateAthClaim(dpopClaims, accessToken);
        validateCnfClaim(jwk, accessToken);
    }

}