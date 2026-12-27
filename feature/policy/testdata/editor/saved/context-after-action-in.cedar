permit (principal, action, resource)
when { action in [Action::"repository:pull"] && context.distribution == "stable" };
