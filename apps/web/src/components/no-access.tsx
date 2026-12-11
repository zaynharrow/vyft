import { LockSimple } from "@phosphor-icons/react";
import { Link } from "react-router";

/** Shown for a project that does not exist or the user may not see. */
export function NoAccess({ project }: { project: string }) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center" data-testid="no-access">
      <LockSimple className="size-8 text-muted-foreground" />
      <h2 className="text-lg font-semibold">Project {project} is not available</h2>
      <p className="max-w-sm text-sm text-muted-foreground">
        It does not exist, or you do not have access to it. Ask an admin to grant you a role in it.
      </p>
      <Link to="/" className="text-sm font-medium underline underline-offset-4">
        Back to projects
      </Link>
    </div>
  );
}
