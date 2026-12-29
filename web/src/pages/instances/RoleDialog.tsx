import type { ReactNode } from "react";

import { InstanceWindow } from "./InstanceWindow";

/** RoleDialog is the small window a role is asked for in. */
export function RoleDialog({
  title,
  hint,
  lead,
  footer,
  onClose,
  children,
}: {
  title: string;
  hint: string;
  lead: string;
  footer: ReactNode;
  onClose: () => void;
  children?: ReactNode;
}) {
  return (
    <InstanceWindow title={title} hint={hint} onClose={onClose} footer={footer}>
      <p className="text-sm text-stone-textSub">{lead}</p>
      {children}
    </InstanceWindow>
  );
}
