// Why the user has to sign in, which the notice search parameter tells the sign-in page:
// password-changed after the user changed its own password, which ended its sessions.
export const signInNotices = ["password-changed"] as const;
