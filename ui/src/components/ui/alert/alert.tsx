import IconAlertCircle from "@tabler/icons-react/icons/IconAlertCircle";
import IconAlertTriangle from "@tabler/icons-react/icons/IconAlertTriangle";
import IconInfoCircle from "@tabler/icons-react/icons/IconInfoCircle";

import styles from "@/components/ui/alert/alert.module.css";

type AlertProps = {
  // What went wrong, and what the user can do about it, or what the user should know: a message.
  children: string;
  // danger for a failure, warning for a risk that the user should know of before going on, as a
  // repository that clients read without a signature, info for a notice about what happened, as
  // why the user is signed out.
  variant?: "danger" | "warning" | "info";
};

const icons = {
  danger: IconAlertCircle,
  warning: IconAlertTriangle,
  info: IconInfoCircle,
} as const;

// A message on the page itself, such as a form's failure that no field explains:
// {error && <Alert>{m.signInFailed()}</Alert>}. A failure is role="alert", so a screen reader
// announces it once it appears; a warning or a notice (variant="info") is role="status", which it
// announces politely. The outcome of an action that leaves the page is a toast instead.
export function Alert({ children, variant = "danger" }: AlertProps) {
  const Icon = icons[variant];
  return (
    <div
      role={variant === "danger" ? "alert" : "status"}
      className={`${styles.alert} ${styles[variant]}`}
    >
      <Icon aria-hidden className={styles.icon} />
      <p className={styles.text}>{children}</p>
    </div>
  );
}
