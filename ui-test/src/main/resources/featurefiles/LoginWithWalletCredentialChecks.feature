@smokeAndRegression @walletLogin @walletPending
Feature: Wallet login rejects credentials and responses it should not accept
  Written from the QA test cases for GH-2563 (WLA Test cases - GH-2563 UI). The wallet steps play the phone.
  The scenario tagged @needsTrustedIssuerCheck (an issuer eSignet does not trust) runs only when the wallet's
  verifier row enforces trusted issuers and walletTrustedIssuerEnforced=true (see the README).
  Scenarios tagged @qaSheetDiffers check what the UI does today, which differs from the QA sheet.

  Background:
    Given user captures the authorize url
    When user opens login with wallet via more ways to sign in if needed
    And user clicks on login with wallet
    Then verify wallet qr code and expiry countdown are displayed

  # QA sheet: the user is taken back to the relying party home page. The UI shows a "credential verification
  # failed" screen with a Retry button that starts a new request.
  @TC_GH-2563_UI_22 @qaSheetDiffers
  Scenario: Verify declining the request in the wallet shows the failed screen and Retry gives a new QR code
    When wallet opens the request from the qr code
    And wallet declines the request
    Then verify the wallet qr screen is "failed"
    And verify the wallet message "credentialVerificationFailed" is shown
    When user clicks retry on the wallet qr screen
    Then verify wallet qr code and expiry countdown are displayed

  # QA sheet: the user is taken back to the relying party home page. The story says "specific message + Start
  # again"; the UI shows the same failed screen with Retry as for a decline.
  @TC_GH-2563_UI_23 @qaSheetDiffers
  Scenario: Verify a wallet without a matching credential ends the login with the failed screen and Retry gives a new QR code
    When wallet opens the request from the qr code
    And wallet reports that it holds no credential matching the request
    Then verify the wallet qr screen is "failed"
    And verify the wallet message "credentialVerificationFailed" is shown
    When user clicks retry on the wallet qr screen
    Then verify wallet qr code and expiry countdown are displayed

  @TC_GH-2563_UI_24
  Scenario: Verify a presentation with a claim changed after signing shows credential verification failed
    When wallet opens the request from the qr code
    And wallet submits a presentation with a claim changed after signing
    Then verify wallet response is rejected without a response code
    And verify the wallet message "credentialVerificationFailed" is shown
    And verify user is taken back to the relying party home page and the login does not continue

  @TC_GH-2563_UI_26 @needsTrustedIssuerCheck
  Scenario: Verify a credential from an issuer that is not trusted cannot be used to log in
    When wallet opens the request from the qr code
    And wallet submits a presentation signed by an issuer eSignet does not trust
    Then verify wallet response is rejected without a response code
    And verify the wallet message "credentialVerificationFailed" is shown
    And verify user is taken back to the relying party home page and the login does not continue

  @TC_GH-2563_UI_27
  Scenario: Verify a credential of a type this wallet login does not accept cannot be used to log in
    When wallet opens the request from the qr code
    And wallet submits a presentation of a credential type the login does not accept
    Then verify wallet response is rejected without a response code
    And verify the wallet message "credentialVerificationFailed" is shown
    And verify user is taken back to the relying party home page and the login does not continue

  @TC_GH-2563_UI_28
  Scenario: Verify a credential whose individual id has no individual in the ID system cannot be used to log in
    When wallet opens the request from the qr code
    And wallet submits a presentation for an individual that does not exist
    Then verify wallet response is accepted and a response code is issued
    When wallet user code is obtained from the response code
    Then verify user code entry screen is displayed on the desktop
    When user enters the wallet user code on the desktop
    And user submits the wallet user code
    Then verify the wallet message "noAccountLinked" is shown
    And verify the wallet message "startAgain" is shown

  # Needs a user the environment's policy check refuses: set walletBlockedIndividualId, otherwise it is skipped.
  @TC_GH-2563_UI_29 @needsBlockedUser
  Scenario: Verify a user blocked by the policy check cannot log in with the wallet
    When wallet opens the request from the qr code
    And wallet submits a presentation for an individual the policy blocks
    Then verify wallet response is accepted and a response code is issued
    When wallet user code is obtained from the response code
    Then verify user code entry screen is displayed on the desktop
    When user enters the wallet user code on the desktop
    And user submits the wallet user code
    Then verify the wallet message "notAllowed" is shown
    And verify the wallet message "startAgain" is shown

  @TC_GH-2563_UI_31
  Scenario: Verify a QR code already opened by one wallet gives an error in a second wallet and the first login still completes
    When wallet opens the request from the qr code
    And a second wallet opens the same request
    Then verify the second wallet gets an error and cannot open the request
    When wallet shares a valid credential for the registered individual
    Then verify wallet response is accepted and a response code is issued
    When wallet user code is obtained from the response code
    Then verify user code entry screen is displayed on the desktop
    When user enters the wallet user code on the desktop
    And user submits the wallet user code
    Then user is navigated to consent screen after authentication
