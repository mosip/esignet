import { useCallback, useEffect, useMemo } from "react";
import { QRCodeSVG } from "qrcode.react";
import { useTranslation, type ComponentRenderContext } from "@thunderid/react";
import useStepPolling from "../../hooks/useStepPolling";
import useCountdown from "../../hooks/useCountdown";
import useOnlineStatus from "../../hooks/useOnlineStatus";
import { setBindingKey } from "../../hooks/useStorage";
import { EXPIRY_WARNING_SEC } from "../../utils/expiry";
import {
  AlertIcon,
  ClockIcon,
  OfflineIcon,
  RefreshIcon,
  Ring,
} from "../common/Icons";
import {
  DEFAULT_QR_SIZE,
  FADED_STATUSES,
  OpenId4VpStatus,
  POLLING_STATUSES,
  claimAutoInitiate,
  clearAutoInitiate,
  formatCountdown,
  hasAutoInitiated,
  resolveQrCodeViewData,
  resolveQrScreen,
  type QrCodeFlowComponent,
} from "./QrCodeModel";

interface QrCodeProps {
  component: QrCodeFlowComponent;
  context: ComponentRenderContext;
}

const I18N = {
  scanTitle: "wallet.scan_title",
  defaultName: "wallet.default_name",
  expiresIn: "wallet.expires_in",
  qrAlt: "wallet.qr_alt",
  dontHaveWallet: "wallet.dont_have_wallet",
  downloadNow: "wallet.download_now",
  loadingTitle: "wallet.loading_title",
  errorTitle: "wallet.error_title",
  errorDesc: "wallet.error_desc",
  tryAgain: "wallet.try_again",
  retry: "wallet.retry",
  expiredTitle: "wallet.expired_title",
  offlineTitle: "wallet.offline_title",
  offlineDesc: "wallet.offline_desc",
  startedSubtitle: "wallet.status.started_subtitle",
  receivedSubtitle: "wallet.status.received_subtitle",
  failedTitle: "wallet.status.failed",
  status: {
    [OpenId4VpStatus.PENDING]: "wallet.status.pending",
    [OpenId4VpStatus.STARTED]: "wallet.status.started",
    [OpenId4VpStatus.RECEIVED]: "wallet.status.received",
    [OpenId4VpStatus.VERIFIED]: "wallet.status.verified",
    [OpenId4VpStatus.COMPLETED]: "wallet.status.verified",
  } as Partial<Record<OpenId4VpStatus, string>>,
  statusDesc: {
    [OpenId4VpStatus.VERIFIED]: "wallet.status.verified_desc",
    [OpenId4VpStatus.COMPLETED]: "wallet.status.verified_desc",
  } as Partial<Record<OpenId4VpStatus, string>>,
} as const;

/**
 * Renders the OpenID4VP wallet URI as a QR code and keeps the step polling
 * (mosip/esignet#2563), following the eSignet UXD frames Desktop 05–12.
 *
 * The request is created by submitting the step's poll action once when the
 * component mounts without a URI (Desktop 05); every later poll re-submits the
 * same action with no inputs and the executor answers with the same view and a
 * refreshed `openid4vpStatus`, which selects the screen:
 *
 * - PENDING: QR with the wallet logo, "Waiting for you to scan…", countdown,
 *   "Don't have …? Download now" link (Desktop 07)
 * - STARTED: faded QR, "approve on your wallet" (Desktop 08)
 * - RECEIVED: faded QR, "you approved the request", "verifying your credentials"
 *   (Desktop 09)
 * - VERIFIED / COMPLETED: no QR, spinner and status text
 * - FAILED after the request existed: faded QR, red "credential verification
 *   failed" line and a Retry button (Desktop 10)
 * - EXPIRED (server-side, or the countdown ran out while PENDING): faded QR,
 *   red line, Retry button, download link (Desktop 11)
 * - no URI in the response (or FAILED before one existed): error banner +
 *   "Try again" (Desktop 06)
 * - browser offline: amber banner above the QR; polling resumes on its own
 *   (Desktop 12)
 */
export default function QrCodeComponent({ component, context }: QrCodeProps) {
  const { t } = useTranslation();
  const additionalData = context.additionalData;
  const online = useOnlineStatus();

  const view = useMemo(
    () => resolveQrCodeViewData(component, additionalData ?? {}),
    [component, additionalData],
  );

  useEffect(() => {
    setBindingKey({
      bindingKey: view.bindingKey ?? null,
      expiresAt: view.expiresAtMs,
    });
  }, [view.bindingKey, view.expiresAtMs]);

  const walletName = view.walletName ?? t(I18N.defaultName);
  const size = component.size ?? DEFAULT_QR_SIZE;

  // The countdown only matters while the QR can still be scanned: once the
  // wallet has opened the request (STARTED) the QR expiry no longer applies.
  const countdownActive =
    view.expiresAtMs !== null && view.status === OpenId4VpStatus.PENDING;
  const remainingSec = useCountdown(view.expiresAtMs, countdownActive);
  const locallyExpired = countdownActive && remainingSec === 0;
  const status: OpenId4VpStatus = locallyExpired
    ? OpenId4VpStatus.EXPIRED
    : view.status;

  const autoKey = view.pollActionRef;
  const screen = resolveQrScreen({
    view,
    online,
    isLoading: context.isLoading,
    locallyExpired,
    autoInitiated: hasAutoInitiated(autoKey),
  });

  const onSubmit = context.onSubmit;
  const pollActionRef = view.pollActionRef;
  const submitPollAction = useCallback(() => {
    if (!onSubmit) return;
    // onSubmit uses the component id as the flow action, so submit under the
    // poll action's ref (the view's NEXT action) rather than this component's id.
    onSubmit({ ...component, id: pollActionRef }, {}, true);
  }, [onSubmit, component, pollActionRef]);

  // A URI means the request exists; a later visit to the step may create a new one.
  useEffect(() => {
    if (view.uri) clearAutoInitiate(autoKey);
  }, [view.uri, autoKey]);

  // Desktop 05: the flow entered this step before the executor ran, so create
  // the request now. Guarded module-wide because the SDK remounts the renderer
  // around every submit.
  const canSubmit = Boolean(onSubmit);
  const isLoading = context.isLoading;
  useEffect(() => {
    if (screen !== "loading" || view.uri || isLoading || !online) return;
    if (!canSubmit) return;
    if (claimAutoInitiate(autoKey)) submitPollAction();
  }, [
    screen,
    view.uri,
    autoKey,
    online,
    canSubmit,
    isLoading,
    submitPollAction,
  ]);

  // Desktop 06 "Try again" / Desktop 10 and 11 "Retry": create a new request
  // through the same action (the executor starts over once a terminal status
  // was shown).
  const retry = () => {
    clearAutoInitiate(autoKey);
    claimAutoInitiate(autoKey);
    submitPollAction();
  };

  useStepPolling({
    enabled:
      Boolean(view.uri) &&
      canSubmit &&
      POLLING_STATUSES.has(status) &&
      screen !== "error",
    intervalMs: view.pollIntervalMs,
    paused: isLoading || !online,
    onPoll: submitPollAction,
  });

  const faded = FADED_STATUSES.has(status);
  const showQr =
    screen === "waiting" ||
    screen === "scanned" ||
    screen === "received" ||
    screen === "failed" ||
    screen === "expired" ||
    screen === "offline";
  const showDownload =
    Boolean(view.appDownloadUri) &&
    (screen === "waiting" || screen === "expired" || screen === "offline");
  const subtitle =
    screen === "waiting" || screen === "offline"
      ? component.label
        ? t(component.label, { walletName })
        : t(I18N.scanTitle)
      : screen === "scanned"
        ? t(I18N.startedSubtitle, { walletName })
        : screen === "received" || screen === "failed"
          ? t(I18N.receivedSubtitle, { walletName })
          : "";
  const statusTitle = I18N.status[status]
    ? t(I18N.status[status] as string, { walletName })
    : "";
  const statusDesc = I18N.statusDesc[status]
    ? t(I18N.statusDesc[status] as string, { walletName })
    : "";

  // Under 30 s the countdown turns into an amber pill so the user notices.
  const expiringSoon =
    remainingSec !== null && remainingSec < EXPIRY_WARNING_SEC;
  const countdown =
    remainingSec !== null && !faded ? (
      <p
        className={`qr-code-countdown${
          expiringSoon ? " qr-code-countdown--warning" : ""
        }`}
        data-testid="qr-code-countdown"
        data-expiring={expiringSoon ? "true" : undefined}
      >
        <ClockIcon />
        <span>{t(I18N.expiresIn)}</span>{" "}
        <strong>{formatCountdown(remainingSec)}</strong>
      </p>
    ) : null;

  const download = showDownload ? (
    <p className="qr-code-download" data-testid="qr-code-download">
      {t(I18N.dontHaveWallet, { walletName })}{" "}
      <a
        href={view.appDownloadUri}
        className="qr-code-download__link"
        target="_blank"
        rel="noopener noreferrer"
        data-testid="qr-code-download-link"
      >
        {t(I18N.downloadNow)}
      </a>
    </p>
  ) : null;

  // clickable qr code
  const qrClick = () => {
    // it will work only when qr code is not scanned
    if (view.status === OpenId4VpStatus.PENDING) {
      window.open(view.uri, "_blank", "noopener,noreferrer");
    }
  };

  return (
    <div
      className="qr-code flex flex-col items-center gap-3 w-full"
      data-testid="qr-code-component"
      data-status={status}
      data-screen={screen}
    >
      {screen === "loading" && (
        <div
          className="qr-code-state"
          data-testid="qr-code-loading"
          role="status"
          aria-live="polite"
        >
          <Ring size="large" />
          <p className="qr-code-state__text">{t(I18N.loadingTitle)}</p>
        </div>
      )}

      {screen === "error" && (
        <div className="qr-code-section" data-testid="qr-code-error">
          <div className="qr-code-banner qr-code-banner--error" role="alert">
            <AlertIcon />
            <div>
              <p className="qr-code-banner__title">
                {t(I18N.errorTitle, { walletName })}
              </p>
              <p className="qr-code-banner__desc">
                {view.failureReason ?? t(I18N.errorDesc)}
              </p>
            </div>
          </div>
          {canSubmit && (
            <button
              type="button"
              className="qr-code-button"
              onClick={retry}
              data-testid="qr-code-retry-button"
            >
              <RefreshIcon />
              {t(I18N.tryAgain)}
            </button>
          )}
        </div>
      )}

      {screen === "offline" && (
        <div
          className="qr-code-banner qr-code-banner--warning"
          role="alert"
          data-testid="qr-code-offline"
        >
          <OfflineIcon />
          <div>
            <p className="qr-code-banner__title">{t(I18N.offlineTitle)}</p>
            <p className="qr-code-banner__desc">{t(I18N.offlineDesc)}</p>
          </div>
        </div>
      )}

      {subtitle && (
        <p className="qr-code-subtitle" data-testid="qr-code-subtitle">
          {subtitle}
        </p>
      )}

      {showQr && (
        <div
          className={`qr-code-frame${faded ? " qr-code-frame--faded" : ""}`}
          data-testid="qr-code-frame"
          aria-hidden={faded ? "true" : undefined}
        >
          <button
            type="button"
            className="qr-code-canvas"
            onClick={qrClick}
            disabled={status !== OpenId4VpStatus.PENDING}
            aria-label={t(I18N.qrAlt, { walletName })}
          >
            <QRCodeSVG
              value={view.uri}
              size={size}
              level="M"
              marginSize={1}
              title={t(I18N.qrAlt, { walletName })}
              style={{ maxWidth: "100%", height: "auto" }}
              // The SVG only clears the modules behind the logo (opacity 0);
              // the rounded white tile with the logo is drawn on top in HTML so
              // it can have round corners and a shadow.
              imageSettings={
                view.walletLogoUrl
                  ? {
                      src: view.walletLogoUrl,
                      height: Math.round(size / 4),
                      width: Math.round(size / 4),
                      excavate: true,
                      opacity: 0,
                    }
                  : undefined
              }
            />
            {view.walletLogoUrl && (
              <span
                className="qr-code-logo"
                aria-hidden="true"
                data-testid="qr-code-logo"
              >
                <img src={view.walletLogoUrl} alt="" />
              </span>
            )}
          </button>
        </div>
      )}

      {(screen === "waiting" ||
        screen === "scanned" ||
        screen === "received") && (
        <p
          className="qr-code-status"
          data-testid="qr-code-status-message"
          role="status"
          aria-live="polite"
        >
          <Ring size="small" />
          <span>{statusTitle}</span>
        </p>
      )}

      {screen === "waiting" && countdown}

      {screen === "verifying" && (
        <div
          className="qr-code-state"
          data-testid="qr-code-verifying"
          role="status"
          aria-live="polite"
        >
          <Ring size="large" />
          <p className="qr-code-state__title">{statusTitle}</p>
          <p className="qr-code-state__text">{statusDesc}</p>
        </div>
      )}

      {screen === "failed" && (
        <div className="qr-code-section" data-testid="qr-code-failed">
          <p className="qr-code-inline-error" role="alert">
            <AlertIcon />
            <span>{t(I18N.failedTitle, { walletName })}</span>
          </p>
          {canSubmit && (
            <button
              type="button"
              className="qr-code-button"
              onClick={retry}
              data-testid="qr-code-retry-button"
            >
              <RefreshIcon />
              {t(I18N.retry)}
            </button>
          )}
        </div>
      )}

      {screen === "expired" && (
        <div className="qr-code-section" data-testid="qr-code-expired">
          <p className="qr-code-inline-error" role="alert">
            <AlertIcon />
            <span>{t(I18N.expiredTitle)}</span>
          </p>
          {canSubmit && (
            <button
              type="button"
              className="qr-code-button"
              onClick={retry}
              data-testid="qr-code-retry-button"
            >
              <RefreshIcon />
              {t(I18N.retry)}
            </button>
          )}
        </div>
      )}

      {download}
      {screen === "offline" && countdown}
    </div>
  );
}
