@smokeAndRegression @walletLogin @walletPending
Feature: Wallet login user code entry on the desktop
  Written from the QA test cases for GH-2563 (WLA Test cases - GH-2563 UI) and checked against the six box code
  entry in oidc-ui. Every scenario starts the same way: the wallet answers the request and the desktop moves to
  the code entry. The number of wrong codes that end the login is walletMaxCodeAttempts (the story and the
  backend default say 2, the QA sheet says 3).
  Scenarios tagged @qaSheetDiffers check what the UI does today, which differs from the QA sheet.
  Scenarios tagged @slow wait for a real countdown (the user code lives about a minute).

  Background:
    Given user captures the authorize url
    When user opens login with wallet via more ways to sign in if needed
    And user clicks on login with wallet
    Then verify wallet qr code and expiry countdown are displayed
    When wallet opens the request from the qr code
    And wallet shares a valid credential for the registered individual
    Then verify wallet response is accepted and a response code is issued
    When wallet user code is obtained from the response code
    Then verify user code entry screen is displayed on the desktop

  @TC_GH-2563_UI_15
  Scenario: Verify one wrong code followed by the correct code still completes the login
    When user enters a wrong wallet user code on the desktop
    And user submits the wallet user code
    Then verify an error is shown for the wrong code
    When user enters the wallet user code on the desktop
    And user submits the wallet user code
    Then user is navigated to consent screen after authentication

  # The QA sheet and the story want the error to name the attempts left ("2 attempts left"). The UI shows that in its
  # user code component, which reads openid4vpUserCodeAttemptsLeft and openid4vpUserCodeError from the flow response.
  # The backend does not send them yet: it answers with the general "Invalid user code" banner only.
  @TC_GH-2563_UI_15 @waitingForBackend
  Scenario: Verify a wrong code shows the attempts left
    When user enters a wrong wallet user code on the desktop
    And user submits the wallet user code
    Then verify the wrong code error is shown and the attempts left go down

  # Where the SDK sends the user once the flow fails is not visible in this repo: the check accepts a redirect
  # to the relying party or the "Too many attempts" text.
  @TC_GH-2563_UI_16 @TC_GH-2563_UI_30 @TC_GH-2563_UI_49
  Scenario: Verify entering wrong user codes until the attempts run out ends the login
    When user enters wrong wallet user codes until the attempts run out
    Then verify the login ends after too many wrong codes

  # Works without the page's countdown: the code's lifetime is counted from the moment it was issued.
  @TC_GH-2563_UI_17 @qaSheetDiffers @slow
  Scenario: Verify an expired user code is refused and does not log the user in
    When user waits until the wallet user code has expired
    And user enters the wallet user code on the desktop
    And user submits the wallet user code
    Then verify the expired user code is refused

  # QA sheet: the user is taken back to the relying party home page. The UI shows a "code has expired" screen
  # with a Start again button, driven by the code's countdown (openid4vpUserCodeExpiresAt), which the backend does
  # not send yet.
  @TC_GH-2563_UI_17 @qaSheetDiffers @slow @waitingForBackend
  Scenario: Verify an expired user code shows the expired screen with Start again
    When user waits for the wallet user code countdown to end
    Then verify the user code expired screen is shown

  # Waits by the page's countdown when it shows one, otherwise by the clock (the code lives walletUserCodeExpirySeconds).
  @TC_GH-2563_UI_18 @slow
  Scenario: Verify the code entered just before its countdown ends is still accepted
    When user waits until the user code countdown shows 10 seconds or less
    And user enters the wallet user code on the desktop
    And user submits the wallet user code
    Then user is navigated to consent screen after authentication

  @TC_GH-2563_UI_19
  Scenario: Verify a character the boxes do not accept is refused with a message
    When user enters a wallet user code that "has a character not allowed" on the desktop
    Then verify the wallet message "invalidCharacter" is shown
    When user enters the wallet user code on the desktop
    And user submits the wallet user code
    Then user is navigated to consent screen after authentication

  # QA sheet: a message about the format is shown for a short code. The UI shows no message for an incomplete
  # code: its Verify button stays disabled, so nothing can be submitted and no attempt is used.
  @TC_GH-2563_UI_19 @qaSheetDiffers
  Scenario: Verify an incomplete code cannot be submitted and does not use up an attempt
    When user enters a wallet user code that "is too short" on the desktop
    Then verify the user code verify button stays disabled
    And verify the user code entry still shows the same attempts left
    When user enters the wallet user code on the desktop
    And user submits the wallet user code
    Then user is navigated to consent screen after authentication
