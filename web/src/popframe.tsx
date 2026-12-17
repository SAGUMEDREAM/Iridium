// Shared popover frame (edit.tsx, groupedit.tsx, newchannel.tsx): header with optional back key
// and title above a scrollable body, with g-slide transition.
import { ChevronLeft } from "lucide-react";
import type { ReactNode } from "react";
import { t } from "./i18n";
import { cn, IconKey } from "./ui";

export function Frame({
  back,
  title = t("profile.edit"),
  dir,
  children,
}: {
  back?: () => void;
  title?: string;
  dir?: "back";
  children: ReactNode;
}) {
  return (
    <div data-dir={dir} className="g-slide flex max-h-[min(calc(600px*var(--s)),var(--available-height))] flex-col" role="dialog" aria-label={title}>
      <header className="flex h-10 shrink-0 items-center gap-0.5 px-1.5 pointer-coarse:h-12">
        {back && (
          <IconKey label={t("nav.back")} onClick={back} tipSide="bottom" className="size-7 pointer-coarse:size-9">
            <ChevronLeft size={16} />
          </IconKey>
        )}
        <h2 className={cn("m-0 min-w-0 flex-1 truncate text-sm font-semibold", !back && "px-2")}>{title}</h2>
      </header>
      <div className="no-bar min-h-0 flex-1 overflow-y-auto px-3.5 pb-3.5">{children}</div>
    </div>
  );
}
