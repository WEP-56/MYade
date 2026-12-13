import { useTranslation } from "@vetta-org/plugin-sdk";
import type { GalleryCard } from "../src/gallery/gallery-store";
import { formatRelativeTime } from "../src/gallery/relative-time";

interface DockProps {
	cards: GalleryCard[];
	total: number;
	loading: boolean;
	busy: boolean;
	keyword: string;
	onKeyword(value: string): void;
	onCreate(): void;
	onImport(): void;
	onRefresh(): void;
	onOpen(card: GalleryCard): void;
	onReveal(card: GalleryCard): void;
}

// The dock is a workspace picker, not a second gallery. Instantiating the
// editor and importing/creating a design both go through the original plugin.
export function DockLaunch({ cards, total, loading, busy, keyword, onKeyword, onCreate, onImport, onRefresh, onOpen, onReveal }: DockProps) {
	const { t, locale } = useTranslation();
	return <div className="myade-launch mx-auto flex h-full w-full max-w-3xl flex-col">
		<div className="myade-start flex shrink-0 items-center gap-2">
			<button type="button" onClick={onCreate} disabled={busy}
				className="flex h-9 min-w-0 flex-1 items-center justify-center gap-1.5 rounded-lg bg-primary text-xs font-medium text-primary-foreground transition hover:opacity-90 disabled:opacity-50">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className="size-4" aria-hidden><path d="M12 4v16M4 12h16"/></svg>
				{t("gallery.hero.create")}
			</button>
			<button type="button" onClick={onImport} disabled={busy}
				className="flex h-9 min-w-0 flex-1 items-center justify-center gap-1.5 rounded-lg border border-border bg-card text-xs font-medium transition hover:bg-accent disabled:opacity-50">
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.75" className="size-4" aria-hidden><path d="M12 3v12m-4-4 4 4 4-4M4 14v5a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-5"/></svg>
				{t("gallery.action.import")} .vetdz
			</button>
		</div>
		<div className="mt-5 mb-2 flex items-center gap-2">
			<h2 className="text-[13px] font-medium">{t("dock.recent")}</h2>
			{total > 0 && <span className="rounded-md bg-muted px-1.5 text-[11px] text-muted-foreground tabular-nums">{total}</span>}
			<div className="min-w-0 flex-1"/>
			{(total > 6 || keyword) && <input type="search" className="h-7 min-w-0 max-w-36 flex-1 rounded-md border border-border px-2 text-xs outline-none focus:border-primary"
				aria-label={t("gallery.search")} placeholder={t("gallery.search")} value={keyword} onChange={ev => onKeyword(ev.target.value)}/>}
			<button type="button" onClick={onRefresh} disabled={loading} className="grid size-7 shrink-0 place-items-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
				aria-label={t("gallery.action.refresh")} title={t("gallery.action.refresh")}>
				<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" className={loading ? "size-4 animate-spin" : "size-4"} aria-hidden>
					<path d="M20 12a8 8 0 1 1-2.34-5.66M20 4v4h-4"/>
				</svg>
			</button>
		</div>
		{!cards.length ?
			<div className="vetd-canvas-bg flex min-h-40 flex-1 flex-col items-center justify-center rounded-xl border border-dashed border-border px-4 py-8 text-center">
				{loading ? <p className="text-xs text-muted-foreground">{t("gallery.loading")}</p> :
					keyword ? <p className="text-xs text-muted-foreground">{t("gallery.search.noMatch")}</p> :
					<button type="button" className="flex flex-col items-center gap-2 rounded-lg p-4 hover:bg-background/60" disabled={busy} onClick={onImport}>
						<svg viewBox="0 0 56 42" className="mb-1 w-14 text-muted-foreground" fill="var(--card)" stroke="currentColor" strokeWidth="1.25" aria-hidden>
							<rect x="6" y="5" width="26" height="30" rx="4" transform="rotate(-12 19 20)"/>
							<rect x="16" y="8" width="34" height="29" rx="4"/><path d="M16 16h34m-22 11h10m-5-5v10"/>
						</svg>
						<span className="text-sm font-medium">{t("dock.drop")}</span>
						<span className="text-xs text-muted-foreground">{t("dock.empty")}</span>
					</button>}
			</div> :
			<div className="myade-recent grid gap-1">
				{cards.map(card => <article key={card.cover.vetdPath} className="group flex min-w-0 items-center gap-1 rounded-lg pr-1 hover:bg-muted focus-within:bg-muted">
					<button type="button" disabled={busy} onClick={() => onOpen(card)} title={card.cover.vetdPath}
						className="flex min-w-0 flex-1 items-center gap-3 rounded-lg py-2 pl-1 text-left">
						<span className="vetd-canvas-bg grid h-12 w-16 shrink-0 place-items-center overflow-hidden rounded-lg border border-border">
							{card.coverDataUrl ? <img className="size-full object-cover" src={card.coverDataUrl} alt=""/> :
								<svg viewBox="0 0 52 36" fill="var(--card)" className="w-12" aria-hidden>
									<rect x="2" y="3" width="29" height="30" rx="3"/><rect x="34" y="3" width="16" height="30" rx="3"/>
									<g fill={card.accent ?? "var(--muted-foreground)"}><rect x="6" y="8" width="20" height="9" rx="2"/><rect x="37" y="8" width="10" height="17" rx="2" opacity=".6"/></g>
									<path stroke="var(--border)" strokeWidth="2" d="M6 22h20m-20 5h14m17 2h10"/>
								</svg>}
						</span>
						<span className="flex min-w-0 flex-col gap-0.5">
							<span className="truncate text-[13px] font-medium">{card.name}</span>
							<span className="truncate text-xs text-muted-foreground">{formatRelativeTime(card.modifiedAt, locale) ?? t("gallery.card.justNow")}</span>
						</span>
					</button>
					<button type="button" className="grid size-7 shrink-0 place-items-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground"
						title={t("gallery.menu.reveal")} aria-label={t("gallery.menu.reveal")} onClick={() => onReveal(card)}>
						<svg viewBox="0 0 24 24" className="size-4" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinejoin="round" aria-hidden>
							<path d="M3 18V6a1 1 0 0 1 1-1h5l3 3h7a2 2 0 0 1 2 2v1H6l-3 8h16l3-8"/>
						</svg>
					</button>
				</article>)}
			</div>}
	</div>;
}
