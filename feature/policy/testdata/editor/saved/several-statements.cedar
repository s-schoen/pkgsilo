permit (principal in Group::"0198c5a2-0000-7000-8000-000000000003", action in Action::"read", resource);

forbid (principal == Identity::"0198c5a2-0000-7000-8000-000000000002", action in [Action::"package:create", Action::"package:publish"], resource in Repository::"0198c5a2-0000-7000-8000-000000000001");
