// The sign-in of a remote address somebody typed: only the fields its kind
// takes.
import type { CloudCreds } from "../../lib/api";
import type { signInKind } from "../../lib/emergency";
import { useT, type TranslationKey } from "../../lib/i18n";
import { useReveal } from "../../lib/useReveal";
import { RevealInput } from "../RevealInput";
import { Rows, SettingRow } from "../storage/rows";
import { EMERGENCY_FIELD } from "./EmergencyParts";

type Kind = ReturnType<typeof signInKind>;

export const NO_SIGN_IN = { s3KeyId: "", s3Secret: "", s3Region: "", restUser: "", restPassword: "" };

export type SignIn = typeof NO_SIGN_IN;

const FIELDS: Record<NonNullable<Kind>, [keyof SignIn, TranslationKey][]> = {
  s3: [
    ["s3KeyId", "recovery.foreignS3KeyId"],
    ["s3Secret", "recovery.foreignS3Secret"],
    ["s3Region", "recovery.foreignS3Region"],
  ],
  b2: [
    ["s3KeyId", "recovery.foreignS3KeyId"],
    ["s3Secret", "recovery.foreignS3Secret"],
  ],
  rest: [
    ["restUser", "recovery.foreignRestUser"],
    ["restPassword", "recovery.foreignRestPassword"],
  ],
};

/** typedSignIn is what goes along with an address of this kind, undefined
 *  while nothing was typed for it. */
export function typedSignIn(kind: Kind, typed: SignIn): CloudCreds | undefined {
  const names = kind ? FIELDS[kind].map(([name]) => name) : [];
  if (names.every((name) => typed[name].trim() === "")) return undefined;
  const sent = { ...NO_SIGN_IN, s3StorageClass: "" };
  for (const name of names) sent[name] = name === "s3Secret" || name === "restPassword" ? typed[name] : typed[name].trim();
  return sent;
}

export function SignInFields({
  kind,
  value,
  onChange,
  onEnter,
}: {
  kind: Kind;
  value: SignIn;
  onChange: (value: SignIn) => void;
  onEnter: () => void;
}) {
  const { t } = useT();
  const reveal = useReveal();
  if (!kind) return null;
  return (
    <Rows>
      {FIELDS[kind].map(([name, label]) => {
        const field = {
          id: `sign-in-${name}`,
          value: value[name],
          spellCheck: false,
          autoComplete: "off",
          onChange: (e: { target: { value: string } }) => onChange({ ...value, [name]: e.target.value }),
          onKeyDown: (e: { key: string }) => {
            if (e.key === "Enter") onEnter();
          },
        };
        return (
          <SettingRow key={name} label={t(label)} htmlFor={field.id}>
            {name === "s3Secret" || name === "restPassword" ? (
              <RevealInput {...reveal} {...field} wrapperClassName="w-72 max-w-full" className={EMERGENCY_FIELD} />
            ) : (
              <input {...field} className={`w-72 max-w-full ${EMERGENCY_FIELD}`} />
            )}
          </SettingRow>
        );
      })}
    </Rows>
  );
}
