// ErrorExplanation shows a failed result the way a person wants to read it: one
// sentence for what went wrong, the next step, and a link to the place in the
// app where that step is done. The tool's own message stays one click away
// under "Details". A result without a code, or with one this client does not
// know, reads as the raw reason does.

import { useInRouterContext, Link } from "react-router-dom";
import { errorPlace, isErrorCode } from "../lib/errorCode";
import { useT, type TranslationKey } from "../lib/i18n";
import { isOwnReason, RunReasonText } from "../lib/runReason";

interface Props {
  /** The raw reason the run or item recorded. */
  reason: string | null | undefined;
  /** The code the server named for it, absent for an error it does not know. */
  code?: string | null;
  /** The element the raw reason sits in when there is no code to explain. */
  as?: "span" | "p";
  className?: string;
}

export function ErrorExplanation({ reason, code, as: Tag = "span", className }: Props) {
  const { t } = useT();
  const inRouter = useInRouterContext();
  if (!isErrorCode(code)) {
    return (
      <Tag className={className} dir={isOwnReason(reason) ? undefined : "ltr"}>
        <RunReasonText reason={reason} t={t} />
      </Tag>
    );
  }
  const place = errorPlace(code);
  return (
    <div className={`flex flex-col gap-1 ${className ?? ""}`}>
      <span className="wrap-break-word">{t(`errorCode.${code}.what` as TranslationKey)}</span>
      <span className="wrap-break-word text-stone-textSub">
        {t(`errorCode.${code}.next` as TranslationKey)}
        {place && inRouter && (
          <>
            {" "}
            <Link to={place.path} className="underline">
              {t("errorCode.goTo").replace("{place}", t(place.label))}
            </Link>
          </>
        )}
      </span>
      {reason && (
        <details className="text-xs text-stone-textMuted">
          <summary className="cursor-pointer">{t("errorCode.details")}</summary>
          <span className="mt-1 block wrap-break-word" dir="ltr">
            <RunReasonText reason={reason} t={t} />
          </span>
        </details>
      )}
    </div>
  );
}
