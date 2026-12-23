import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import LoadingIndicator from "../components/LoadingIndicator";
import UserCodeInput from "../components/UserCodeComponent/UserCodeInput";
import { USER_CODE_LENGTHS } from "../components/UserCodeComponent/userCode";
import {
  CheckIcon,
  CopyIcon,
  LockIcon,
} from "../components/common/Icons";
import { useAppTranslation } from "../hooks/useAppTranslation";
import {
  InvalidResponseCodeError,
  fetchUserCode,
  readResponseCode,
  readState,
} from "../services/user-code.service";

const I18N = {
  title: "code_page.title",
  desc: "code_page.desc",
  descGeneric: "code_page.desc_generic",
  copy: "code_page.copy",
  copied: "code_page.copied",
  howTitle: "code_page.how_title",
  stepCopy: "code_page.step_copy",
  stepBack: "code_page.step_back",
  stepPaste: "code_page.step_paste",
  neverShare: "code_page.never_share",
  loading: "code_page.loading",
  invalidTitle: "code_page.invalid_title",
  invalidDesc: "code_page.invalid_desc",
  errorTitle: "code_page.error_title",
  errorDesc: "code_page.error_desc",
  inputLabel: "user_code.input_label",
  completeTitle: "code_page.complete_title",
  completeDesc: "code_page.complete_desc",
  closeCountdown: "code_page.close_countdown",
  closeFallback: "code_page.close_fallback",
} as const;

const COPIED_FEEDBACK_MS = 2000;
const COMPLETION_CLOSE_DELAY_SEC = 3;

/**
 * "Code Page" (eSignet UXD): the page the wallet opens on the phone after a
 * successful presentation. It is served outside the ThunderID flow: it reads
 * `response_code` from the URL (query or fragment), exchanges it for the user
 * code and shows the code read-only, without an expiry, with a "Copy code"
 * button (green "Copied" with a tick once pressed) and the "How to use it"
 * steps, so the user can type it on the desktop login page. The relying
 * party's name is shown when the server returns `clientName`.
 */
export default function UserCodePage() {
  const { t } = useAppTranslation();
  const responseCode = useMemo(() => readResponseCode(), []);
  const state = useMemo(() => readState(), []);
  const [copied, setCopied] = useState(false);
  const [closeCountdown, setCloseCountdown] = useState(
    COMPLETION_CLOSE_DELAY_SEC,
  );
  const [closeAttempted, setCloseAttempted] = useState(false);

  const query = useQuery({
    queryKey: ["user-code", responseCode],
    queryFn: () => fetchUserCode(responseCode, state),
    enabled: responseCode !== "",
    retry: false,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
  });

  useEffect(() => {
    if (!query.data?.completed) return;

    const countdownId = window.setInterval(() => {
      setCloseCountdown((seconds) => Math.max(seconds - 1, 0));
    }, 1000);
    const closeId = window.setTimeout(() => {
      window.clearInterval(countdownId);
      setCloseCountdown(0);
      window.close();
      setCloseAttempted(true);
    }, COMPLETION_CLOSE_DELAY_SEC * 1000);

    return () => {
      window.clearInterval(countdownId);
      window.clearTimeout(closeId);
    };
  }, [query.data?.completed]);

  const copy = async (code: string) => {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
      setTimeout(() => setCopied(false), COPIED_FEEDBACK_MS);
    } catch {
      // Clipboard access can be denied; the code stays visible to copy by hand.
    }
  };

  let body;
  if (!responseCode || query.error instanceof InvalidResponseCodeError) {
    body = (
      <Message
        testId="user-code-page-invalid"
        title={t(I18N.invalidTitle)}
        description={t(I18N.invalidDesc)}
      />
    );
  } else if (query.isPending) {
    body = (
      <div
        className="flex flex-col items-center gap-3 py-6"
        data-testid="user-code-page-loading"
      >
        <LoadingIndicator size="medium" />
        <p className="user-code-page__desc">{t(I18N.loading)}</p>
      </div>
    );
  } else if (query.error || !query.data) {
    body = (
      <Message
        testId="user-code-page-error"
        title={t(I18N.errorTitle)}
        description={t(I18N.errorDesc)}
      />
    );
  } else if (query.data.completed) {
    body = (
      <>
        <div className="user-code-page__identity" aria-hidden="true">
          <img className="user-code-page__esignet-logo" alt="" />
        </div>
        <div
          className="user-code-page__completed flex flex-col items-center gap-3 text-center"
          data-testid="user-code-page-completed"
          role="status"
          aria-live="polite"
        >
          <span className="user-code-page__success-icon" aria-hidden="true">
            <CheckIcon />
          </span>
          <h1 className="user-code-page__title">{t(I18N.completeTitle)}</h1>
          <p className="user-code-page__desc">{t(I18N.completeDesc)}</p>
          <hr className="user-code-page__divider" />
          <div className="user-code-page__close-status">
            {!closeAttempted && (
              <span className="user-code-page__close-count">
                {closeCountdown}
              </span>
            )}
            <p>
              {closeAttempted
                ? t(I18N.closeFallback)
                : t(I18N.closeCountdown, {
                    seconds: closeCountdown,
                  })}
            </p>
          </div>
        </div>
      </>
    );
  } else {
    const code = query.data.userCode;
    const clientName = query.data.clientName;
    const boxed = (USER_CODE_LENGTHS as readonly number[]).includes(
      code.length,
    );
    body = (
      <div
        className="flex flex-col items-center gap-4"
        data-testid="user-code-page-code"
      >
        <h1 className="user-code-page__title">{t(I18N.title)}</h1>
        <p className="user-code-page__desc text-center">
          {clientName ? t(I18N.desc, { clientName }) : t(I18N.descGeneric)}
        </p>
        {boxed ? (
          <UserCodeInput
            id="code-page"
            value={code}
            length={code.length}
            disabled
            showExpiry={false}
            ariaLabel={t(I18N.inputLabel)}
          />
        ) : (
          <p
            className="user-code__plain"
            data-testid="user-code-page-plain"
            aria-label={t(I18N.inputLabel)}
          >
            {code}
          </p>
        )}
        <button
          type="button"
          className={`qr-code-button user-code-page__copy${
            copied ? " user-code-page__copy--done" : ""
          }`}
          data-testid="user-code-page-copy"
          data-copied={copied ? "true" : undefined}
          aria-live="polite"
          onClick={() => copy(code)}
        >
          {copied ? <CheckIcon /> : <CopyIcon />}
          {copied ? t(I18N.copied) : t(I18N.copy)}
        </button>
        <hr className="user-code-page__divider" />
        <section
          className="user-code-page__how"
          data-testid="user-code-page-how"
        >
          <h2 className="user-code-page__how-title">{t(I18N.howTitle)}</h2>
          <ol className="user-code-page__steps">
            {[I18N.stepCopy, I18N.stepBack, I18N.stepPaste].map((key, i) => (
              <li key={key}>
                <span className="user-code-page__step-no" aria-hidden="true">
                  {i + 1}
                </span>
                <span>{t(key)}</span>
              </li>
            ))}
          </ol>
          <p className="user-code-page__note">
            <LockIcon />
            <span>{t(I18N.neverShare)}</span>
          </p>
        </section>
      </div>
    );
  }

  return (
    <div
      className={`user-code-page w-full mx-auto my-auto px-4 py-6 md:z-10${
        query.data?.completed ? " user-code-page--completed" : ""
      }`}
    >
      {query.data?.completed && (
        <>
          <span
            className="user-code-page__decoration user-code-page__decoration--top"
            aria-hidden="true"
          />
          <span
            className="user-code-page__decoration user-code-page__decoration--bottom"
            aria-hidden="true"
          />
        </>
      )}
      <div
        className={`multipurpose-login-card user-code-page__card w-full shadow-lg px-6 pb-8${
          query.data?.completed
            ? " user-code-page__card--completed max-w-[464px] mx-auto"
            : ""
        }`}
      >
        {!query.data?.completed && (
          <div className="user-code-page__strip" aria-hidden="true" />
        )}
        {body}
      </div>
    </div>
  );
}

function Message({
  testId,
  title,
  description,
}: {
  testId: string;
  title: string;
  description: string;
}) {
  return (
    <div
      className="flex flex-col items-center gap-2 text-center"
      data-testid={testId}
      role="alert"
    >
      <h1 className="user-code-page__title">{title}</h1>
      <p className="user-code-page__desc">{description}</p>
    </div>
  );
}
