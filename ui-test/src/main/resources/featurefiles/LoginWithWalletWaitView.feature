@smokeAndRegression @walletLogin @walletPending
Feature: Wallet login wait view on the desktop
  Written from the QA test cases for GH-2563 (WLA Test cases - GH-2563 UI) and checked against the QR view in
  oidc-ui. These scenarios check what the desktop shows while it waits for the wallet. The wallet steps play the
  phone.
  Scenarios tagged @qaSheetDiffers check what the UI does today, which differs from the QA sheet.
  Scenarios tagged @slow wait for a real countdown.

  Background:
    Given user captures the authorize url
    When user opens login with wallet via more ways to sign in if needed

  @TC_GH-2563_UI_01
  Scenario: Verify the login page shows the login with wallet option for a relying party with wallet login enabled
    Then verify login title and subtitle are displayed
    And verify the login with wallet option is displayed

  # The sheet registers a relying party without the wallet ACR; this asks for the login without that ACR instead,
  # which is what decides whether the login page offers the wallet (a client of its own without the ACR would be the
  # other way to show it).
  @TC_GH-2563_UI_02
  Scenario: Verify the login page shows no wallet option when the request does not ask for the wallet ACR
    When user opens the login again without the wallet ACR
    Then verify login title and subtitle are displayed
    And verify the login page shows no wallet option

  @TC_GH-2563_UI_03
  Scenario: Verify selecting the wallet option on a desktop shows a QR code with a countdown and no refresh option
    When user clicks on login with wallet
    Then verify wallet qr code and expiry countdown are displayed
    And verify the wallet qr countdown decreases while waiting
    And verify there is no refresh option next to the wallet qr code

  @TC_GH-2563_UI_06
  Scenario: Verify the wait view shows a message for each step without reloading the page
    When user clicks on login with wallet
    Then verify wallet qr code and expiry countdown are displayed
    And verify the wallet message "waitingForScan" is shown
    When wallet opens the request from the qr code
    Then verify the wallet qr screen is "scanned"
    And verify the wallet message "openedInWallet" is shown
    When wallet shares a valid credential for the registered individual
    Then verify the wallet qr screen is "received"
    And verify the wallet message "verifyingCredentials" is shown

  # The interval is chosen by the backend: it sends openid4vpPollIntervalSeconds with every answer (2 seconds once the
  # wallet has opened the request, 5 while pending), and the UI uses that value first. The 20 and 25 seconds in
  # flow-esignet.yaml (activePollInterval, pollInterval) are only the fallback for an answer without it.
  @TC_GH-2563_UI_07
  Scenario: Verify the desktop checks the status every 2 to 3 seconds once the wallet has opened the request
    When user clicks on login with wallet
    Then verify wallet qr code and expiry countdown are displayed
    When wallet opens the request from the qr code
    And user waits 20 seconds on the wallet screen
    Then verify the desktop checked the wallet status every 2 to 3 seconds

  # QA sheet: the user is taken back to the relying party home page; the story says "Request expired, Start again".
  # The check accepts an expired or failed screen or the relying party: what matters is that the wait ends.
  @TC_GH-2563_UI_09 @qaSheetDiffers @slow
  Scenario: Verify a request the wallet opened and never answered ends the wait once its time is up
    When user clicks on login with wallet
    Then verify wallet qr code and expiry countdown are displayed
    When wallet opens the request from the qr code
    Then verify the wallet request ends without a login once its time is up

  # QA sheet: the user is taken back to the relying party home page. The story and the UI show an expired
  # screen instead (story: "QR expired, Refresh"), whose Retry button starts a new request.
  @TC_GH-2563_UI_08 @qaSheetDiffers @slow
  Scenario: Verify a QR code that is not scanned before its countdown ends shows the expired screen and Retry gives a new QR code
    When user clicks on login with wallet
    Then verify wallet qr code and expiry countdown are displayed
    When user does not scan and waits for the qr countdown to end
    Then verify the wallet qr screen is "expired"
    And verify the wallet message "qrExpired" is shown
    When user clicks retry on the wallet qr screen
    Then verify wallet qr code and expiry countdown are displayed

  # QA sheet: an error with Retry. The UI shows an offline banner and resumes by itself when the network
  # returns; there is no Retry button.
  @TC_GH-2563_UI_10 @qaSheetDiffers @walletOffline
  Scenario: Verify losing the network on the desktop shows the offline banner and the wait resumes by itself
    When user clicks on login with wallet
    Then verify wallet qr code and expiry countdown are displayed
    When user goes offline on the desktop for 10 seconds
    Then verify the wallet qr screen is "offline"
    And verify the wallet message "offline" is shown
    When user goes back online on the desktop
    Then verify the wallet qr screen is "waiting"
