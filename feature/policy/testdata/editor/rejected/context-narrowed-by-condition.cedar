permit (principal, action, resource)
when { action == Action::"repository:pull" && context.distribution == "stable" };
