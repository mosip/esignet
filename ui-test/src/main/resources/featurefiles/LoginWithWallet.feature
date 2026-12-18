@smokeAndRegression
Feature: Login with a digital wallet in eSignet using OpenID4VP
  This feature file is for verifying the wallet based login. The browser steps drive the eSignet UI and the wallet
  steps play the phone: a simulated OpenID4VP wallet (utils.WalletSimulator) that fetches the request, presents a
  signed credential and exchanges the response code for the user code.

  @smoke @walletLogin @TC_GH-2563_UI_14 @TC_GH-2563_UI_21 @TC_GH-2563_UI_47
  Scenario: Verify user logs in with a wallet on a different device using the correct user code
   Given user captures the authorize url
   Then verify login title and subtitle are displayed
   When user opens login with wallet via more ways to sign in if needed
   And user clicks on login with wallet
   Then verify wallet qr code and expiry countdown are displayed

   When wallet opens the request from the qr code
   Then verify the wallet request is valid
   When wallet shares a valid credential for the registered individual
   Then verify wallet response is accepted and a response code is issued
   When wallet user code is obtained from the response code
   Then verify user code entry screen is displayed on the desktop

   When user enters the wallet user code on the desktop
   And user submits the wallet user code
   Then user is navigated to consent screen after authentication
   When user clicks on allow button in consent screen
   Then verify user is navigated to user profile page
