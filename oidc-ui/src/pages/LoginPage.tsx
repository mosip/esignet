import { useState } from "react";
import { SignIn } from "@thunderid/react";

const MAX_ATTEMPTS_MESSAGE =
  "Max Attempts reached. Please try to sign in again.";

function isMaxAttemptsError(error: unknown): boolean {
  if (!error || typeof error !== "object") {
    return false;
  }
  const err = error as { code?: unknown; message?: unknown };
  const code = typeof err.code === "string" ? err.code : "";
  if (
    code === "max_auth_attempts_reached" ||
    code === "max_otp_attempts_reached"
  ) {
    return true;
  }
  const message = typeof err.message === "string" ? err.message : "";
  return (
    message.includes("Max Attempts reached") ||
    message.includes("Maximum OTP attempts reached") ||
    message.includes("max_auth_attempts_reached") ||
    message.includes("max_otp_attempts_reached")
  );
}

// Reached only with a live transaction; main.tsx redirects bare /signin to the RP first.
export default function LoginPage() {
  const [maxAttemptsReached, setMaxAttemptsReached] = useState(false);

  const handleRetry = () => {
    window.location.reload();
  };

  return (
    // Fluid width, capped at the SDK's 420px card width.
    <div
      className={
        "!rounded-lg w-full max-w-[420px] mx-auto md:z-10 md:m-auto py-4"
      }
    >
      {maxAttemptsReached ? (
        <div
          className="multipurpose-login-card w-full shadow-lg px-6 py-8 flex flex-col items-center gap-4 text-center"
          data-testid="max-attempts-card"
          role="alert"
        >
          <p className="text-base font-medium text-gray-800">
            {MAX_ATTEMPTS_MESSAGE}
          </p>
          <button
            type="button"
            className="qr-code-button"
            data-testid="max-attempts-retry-button"
            onClick={handleRetry}
          >
            Retry
          </button>
        </div>
      ) : (
        <SignIn
          revalidateOnChangeAfterBlur
          onSuccess={() => {
            window.onbeforeunload = null;
          }}
          onError={(error) => {
            window.onbeforeunload = null;
            if (isMaxAttemptsError(error)) {
              setMaxAttemptsReached(true);
            }
          }}
        />
      )}
    </div>
  );
}
