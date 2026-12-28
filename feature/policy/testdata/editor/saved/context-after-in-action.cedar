permit (principal, action, resource)
when { Action::"repository:pull" in action && context.distribution == "stable" };

permit (principal, action, resource)
when { Action::"repository:pull" in [action] && context.distribution == "stable" };
