@smokeAndRegression @walletLogin @walletPending
Feature: Wallet login code page shown on the phone
  Written from the QA test cases for GH-2563 (WLA Test cases - GH-2563 UI) and checked against the code page in
  oidc-ui. After the wallet answers, the phone browser opens the eSignet code page. These scenarios open that link
  in a second browser tab, which plays the phone browser.
  Scenarios tagged @qaSheetDiffers check what the UI does today, which differs from the QA sheet.

  Background:
    Given user captures the authorize url
    When user opens login with wallet via more ways to sign in if needed
    And user clicks on login with wallet
    Then verify wallet qr code and expiry countdown are displayed
    When wallet opens the request from the qr code
    And wallet shares a valid credential for the registered individual
    Then verify wallet response is accepted and a response code is issued

  # QA sheet: the page shows the code with a countdown, eSignet branding and a message. The code page shows
  # the code read-only with a Copy button and "How to use it" steps, and no countdown.
  @TC_GH-2563_UI_11 @qaSheetDiffers
  Scenario: Verify the phone shows the code page with the login code, a copy button and how to use it
    When the phone page link is "opened for the first time" in a new browser tab
    Then verify the phone page shows the login code and how to use it

  @TC_GH-2563_UI_12
  Scenario: Verify a code page link with its last character changed shows that the link is no longer valid
    When the phone page link is "changed at its last character" in a new browser tab
    Then verify the phone page shows that the link is no longer valid

  # The wallet's response code works once (story: a reused link is rejected).
  @TC_GH-2563_UI_12
  Scenario: Verify a code page link that was already used shows that the link is no longer valid
    When the phone page link is "opened for the first time" in a new browser tab
    Then verify the phone page shows the login code and how to use it
    When the phone page link is "opened again" in a new browser tab
    Then verify the phone page shows that the link is no longer valid

  # Same device: the browser that started the login opens the wallet's redirect. The server then finishes the login
  # without a user code, the code page says so, and the desktop goes on to the consent page by itself.
  @TC_GH-2563_UI_20
  Scenario: Verify a login finished in the browser it started in completes without a user code
    When the phone page link is "opened in the browser the login started in" in a new browser tab
    Then verify the phone page shows that the login is complete
    When user returns to the desktop browser tab
    Then user is navigated to consent screen after authentication
