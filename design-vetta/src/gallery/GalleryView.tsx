import { useTranslation } from "@vetta-org/plugin-sdk";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ConfirmDialog } from "../canvas/ConfirmDialog";
import { SHARE_EXTENSION, SHARE_PREVIEW_EXTENSIONS } from "../export/share-format";
import { getPluginCtx, notify } from "../plugin-context";
import { GALLERY_VIEW_ID } from "../tab-ids";
import { AllProjectsView } from "./AllProjectsView";
import { CardContextMenu, type CardMenuAnchor } from "./CardContextMenu";
import { CreateDesignDialog } from "./CreateDesignDialog";
import { GalleryCard } from "./GalleryCard";
import { GalleryCardSkeleton } from "./GalleryCardSkeleton";
import { GalleryHero } from "./GalleryHero";
import { GalleryToolbarLeft, GalleryToolbarRight } from "./GalleryToolbar";
import { SectionHeader } from "./SectionHeader";
import { hasMoreProjects, homeVisibleCount, PROJECT_GRID_CLASS } from "./gallery-layout";
import { useGalleryColumns } from "./use-gallery-columns";
import {
	archiveProject,
	type CreatedDesign,
	createDesignProject,
	exportDesignByPath,
	importDesignPackage,
	isSharePackageName,
	revealProject,
} from "./gallery-actions";
import { filterGalleryProjects, type GalleryDesign } from "./gallery-model";
import { type GalleryCard as GalleryCardData, getCachedSnapshot, isGalleryAbortError, loadGallery } from "./gallery-store";
import { openProjectFromGallery } from "./open-project";
import { scaffoldDesign } from "../vetd/scaffold";
import { DockLaunch } from "../../host/DockLaunch";
import { loadDock } from "./gallery-store";
import { select, toast, trustLocal } from "../../host/session";

/**
 * 设计画廊：所有「带设计稿的项目」的注册中心。
 *
 * 数据在每次进入时重扫一遍（每个项目一次 readDir，便宜），但先用上一次的缓存渲染，
 * 免得每次进来都白屏一下。自己建/导/归档后走局部更新，不重扫。
 */
export function GalleryView({ dockCwd }: { dockCwd?: string } = {}) {
	const { t } = useTranslation();
	const [snapshot, setSnapshot] = useState(() => dockCwd ? null : getCachedSnapshot());
	const [loading, setLoading] = useState(!!dockCwd || !getCachedSnapshot());
	const [keyword, setKeyword] = useState("");
	const [menu, setMenu] = useState<CardMenuAnchor | null>(null);
	const [creating, setCreating] = useState(false);
	/** 首页（≤3 行资产 + 风格库）或全部设计列表页。 */
	const [view, setView] = useState<"home" | "projects">("home");
	const [busy, setBusy] = useState(false);
	const [dragging, setDragging] = useState(false);
	const [archiveTarget, setArchiveTarget] = useState<GalleryCardData | null>(null);
	/** 右键菜单的定位基准：菜单是这个容器的 absolute 子节点。 */
	const rootRef = useRef<HTMLDivElement | null>(null);
	const loadAbortRef = useRef<AbortController | null>(null);

	const refresh = useCallback(
		async () => {
			loadAbortRef.current?.abort();
			const controller = new AbortController();
			loadAbortRef.current = controller;
			setLoading(true);
			try {
				const next = dockCwd ? await loadDock(dockCwd, controller.signal) : await loadGallery(controller.signal);
				if (!controller.signal.aborted) setSnapshot(next);
			} catch (error) {
				if (!controller.signal.aborted && !isGalleryAbortError(error)) {
					notify({ message: t("gallery.load.failed"), error });
				}
			} finally {
				if (loadAbortRef.current === controller) {
					loadAbortRef.current = null;
					if (!controller.signal.aborted) setLoading(false);
				}
			}
		},
		[t, dockCwd],
	);

	useEffect(() => {
		void refresh();
		return () => loadAbortRef.current?.abort();
	}, [refresh, dockCwd]);

	/** 导完直接进项目看设计：包里已经有成品，用户刚表达的意图就是「打开它」。 */
	const enterCreated = useCallback(
		async (created: CreatedDesign) => {
			if (!dockCwd) await refresh();
			await openProjectFromGallery({ cwd: created.cwd, vetdPath: created.vetdPath });
		},
		[refresh, dockCwd],
	);

	// MYade owns workspace creation. New designs live directly in the selected workspace.
	const onCreate = useCallback(
		async (name: string) => {
			setBusy(true);
			try {
				const created = await createDesignProject(name);
				setCreating(false);
				const result = await scaffoldDesign(getPluginCtx().fs, created.cwd, name);
				trustLocal(result.vetdPath);
				await select(created.cwd, result.vetdPath);
			} catch (error) {
				notify({ message: t("gallery.create.failed"), error });
			} finally {
				setBusy(false);
			}
		},
		[t],
	);

	const importBytes = useCallback(
		async (fileName: string, bytes: Uint8Array) => {
			setBusy(true);
			try {
				const created = await importDesignPackage(fileName, bytes);
				notify({ message: t("gallery.import.done"), variant: "success", durationMs: 3000 });
				await enterCreated(created);
			} catch (error) {
				notify({ message: t("gallery.import.failed"), error });
			} finally {
				setBusy(false);
			}
		},
		[enterCreated, t],
	);

	/** 按钮入口：走宿主的原生选择框，内容随选择一起回来（插件读不了项目外的文件）。 */
	const onPickImport = useCallback(async () => {
		try {
			const picked = await getPluginCtx().official.dialog.openFiles({
				title: t("gallery.import.title"),
				filters: [{ name: t("gallery.import.filter"), extensions: [...SHARE_PREVIEW_EXTENSIONS] }],
			});
			const file = picked[0];
			if (!file) return;
			await importBytes(file.name, Uint8Array.from(atob(file.data), (char) => char.charCodeAt(0)));
		} catch (error) {
			notify({ message: t("gallery.import.failed"), error });
		}
	}, [importBytes, t]);

	const onDrop = useCallback(
		async (event: React.DragEvent) => {
			event.preventDefault();
			setDragging(false);
			const file = [...event.dataTransfer.files].find((candidate) => isSharePackageName(candidate.name));
			if (!file) {
				notify({ message: t("gallery.import.wrongType", { ext: SHARE_EXTENSION }) });
				return;
			}
			if (file.size > 100 * 1024 * 1024) { toast("分享包超过 100 MB"); return; }
			// 拖进来的 File 直接就能读字节，不需要任何宿主授权。
			await importBytes(file.name, new Uint8Array(await file.arrayBuffer()));
		},
		[importBytes, t],
	);

	const onExport = useCallback(
		async (design: GalleryDesign) => {
			setMenu(null);
			setBusy(true);
			notify({ message: t("gallery.export.started", { name: design.name }) });
			try {
				const path = await exportDesignByPath(design.vetdPath);
				// 用户在另存为对话框里取消：什么都没写盘，也不需要提示。
				if (path === null) return;
				notify({ message: t("gallery.export.done", { path }), variant: "success", durationMs: 4000 });
			} catch (error) {
				notify({ message: t("gallery.export.failed"), error });
			} finally {
				setBusy(false);
			}
		},
		[t],
	);

	const onArchive = useCallback(
		async (card: GalleryCardData) => {
			setArchiveTarget(null);
			try {
				await archiveProject(card.cwd);
				// 局部更新即可：归档只从列表里拿走一张卡，没必要重扫全部项目。
				setSnapshot((prev) =>
					prev ? { ...prev, cards: prev.cards.filter((item) => item.cwd !== card.cwd) } : prev,
				);
			} catch (error) {
				notify({ message: t("gallery.archive.failed"), error });
			}
		},
		[t],
	);

	// memo 不只是省一次 filter：AllProjectsView 以数组引用变化为「重置分页」的信号。
	const cards = useMemo(() => filterGalleryProjects(snapshot?.cards ?? [], keyword), [snapshot, keyword]);
	const designCount = useMemo(() => cards.reduce((total, card) => total + card.designs.length, 0), [cards]);
	const empty = !loading && (snapshot?.cards.length ?? 0) === 0;
	/** 没有缓存可先画的首次扫描：项目多时要等几秒，这段时间铺骨架而不是「0 个项目」。 */
	const initialLoading = loading && snapshot === null;

	/** 首页资产宫格：量出实际列数，只铺前 3 行，其余收进列表页。 */
	const { ref: homeGridRef, columns } = useGalleryColumns();
	const homeCount = homeVisibleCount(cards.length, columns);
	const overflowing = hasMoreProjects(cards.length, columns);

	const openCard = useCallback((card: GalleryCardData) => {
		void openProjectFromGallery({ cwd: card.cwd, vetdPath: card.cover.vetdPath }).catch(err => toast("无法打开设计", err));
	}, []);

	const openCardMenu = useCallback((event: React.MouseEvent, card: GalleryCardData) => {
		event.preventDefault();
		const box = rootRef.current?.getBoundingClientRect();
		setMenu({
			card,
			x: event.clientX - (box?.left ?? 0),
			y: event.clientY - (box?.top ?? 0),
		});
	}, []);

	/**
	 * 页头接管。首页把工具栏长在 Hero 里（见 GalleryHero 的说明），页头因此只需要
	 * 收掉宿主标题、留作窗口拖拽区；「全部设计」列表页没有 Hero，工具栏回到页头。
	 *
	 * 只在页头真正依赖的状态变化时同步，避免首页每次按键、弹窗或拖拽都重置宿主页头。
	 */
	const headerCount = view === "projects" ? cards.length : 0;
	const headerKeyword = view === "projects" ? keyword : "";
	const headerLoading = view === "projects" ? loading : false;
	const headerBusy = view === "projects" ? busy : false;
	useEffect(() => {
		if (view !== "projects") {
			// immersive：页头浮在画廊之上，Hero 从窗口第一像素开始铺，
			// 不再被 44px 页头推出一条谁也画不了的空带。
			getPluginCtx().ui.setWorkspaceViewHeader(GALLERY_VIEW_ID, { hideTitle: true, immersive: true });
			return;
		}
		getPluginCtx().ui.setWorkspaceViewHeader(GALLERY_VIEW_ID, {
			hideTitle: true,
			left: (
				<GalleryToolbarLeft
					view={view}
					count={headerCount}
					keyword={headerKeyword}
					onKeywordChange={setKeyword}
					onBack={() => setView("home")}
				/>
			),
			right: (
				<GalleryToolbarRight
					loading={headerLoading}
					busy={headerBusy}
					onRefresh={() => void refresh()}
					onImport={() => void onPickImport()}
					onCreate={() => setCreating(true)}
				/>
			),
		});
	}, [view, headerCount, headerKeyword, headerLoading, headerBusy, refresh, onPickImport]);

	// 离开画廊就把页头还给宿主（否则切到别的页面还挂着已卸载组件的节点）。
	useEffect(() => () => getPluginCtx().ui.setWorkspaceViewHeader(GALLERY_VIEW_ID, null), []);

	// 首页与空态共用同一块 Hero，只有副标题和统计随「库里有没有东西」变。
	const hero = (
		<GalleryHero
			projectCount={cards.length}
			designCount={designCount}
			empty={empty}
			loading={loading}
			busy={busy}
			keyword={keyword}
			onKeywordChange={setKeyword}
			onRefresh={() => void refresh()}
			onImport={() => void onPickImport()}
			onCreate={() => setCreating(true)}
		/>
	);

	return (
		// biome-ignore lint/a11y/noStaticElementInteractions: 整页都是分享包的放置区
		<div
			ref={rootRef}
			className="relative flex h-full w-full flex-col overflow-hidden"
			onDragOver={(event) => {
				event.preventDefault();
				setDragging(true);
			}}
			onDragLeave={(event) => {
				// 只在真正离开整个区域时收起提示，否则掠过子元素会一直闪。
				if (event.currentTarget.contains(event.relatedTarget as Node | null)) return;
				setDragging(false);
			}}
			onDrop={onDrop}
		>
			<div className={dockCwd ? "vetd-gallery-scroll min-h-0 flex-1 overflow-y-auto overflow-x-hidden p-3" :
				"vetd-gallery-scroll flex-1 overflow-y-auto overflow-x-hidden px-5 pb-8"}>
				{dockCwd ? (
					<DockLaunch cards={cards} total={snapshot?.cards.length ?? 0} busy={busy} loading={loading}
						keyword={keyword} onKeyword={setKeyword} onOpen={openCard} onCreate={() => setCreating(true)}
						onImport={() => void onPickImport()} onRefresh={() => void refresh()}
						onReveal={card => void revealProject(card.cover.vetdPath).catch(error => notify({ message: t("gallery.reveal.failed"), error }))}/>
				) : view === "projects" ? (
					// 全部设计：整页宫格，滚动到底部自动翻页。
					<>
						<AllProjectsView cards={cards} onOpen={openCard} onCardContextMenu={openCardMenu} />
						{cards.length === 0 ? (
							<p className="mt-8 text-center text-xs text-muted-foreground">{t("gallery.search.noMatch")}</p>
						) : null}
					</>
				) : empty ? (
					<>
						{hero}
						<button type="button" disabled={busy} onClick={() => void onPickImport()}
							className="vetd-canvas-bg flex min-h-52 w-full flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-border p-6 text-muted-foreground hover:text-foreground">
							<span className="text-sm font-medium">{t("dock.drop")}</span>
							<span className="text-xs">{t("dock.empty")}</span>
						</button>
					</>
				) : (
					<>
						{hero}
						<section>
							<SectionHeader
								title={t("gallery.section.mine")}
								badge={initialLoading ? undefined : t("gallery.count", { count: cards.length })}
								action={
									overflowing ? (
										<button
											type="button"
											onClick={() => setView("projects")}
											className="group flex shrink-0 items-center gap-1 rounded-lg px-2 py-1 text-xs text-muted-foreground transition-colors hover:bg-accent/60 hover:text-foreground"
										>
											{t("gallery.section.more")}
											<svg
												viewBox="0 0 24 24"
												className="size-3 transition-transform duration-200 group-hover:translate-x-0.5"
												fill="none"
												stroke="currentColor"
												strokeWidth="2"
												aria-hidden
											>
												<path d="M10 6l6 6-6 6" strokeLinecap="round" strokeLinejoin="round" />
											</svg>
										</button>
									) : null
								}
							/>
							<div
								ref={homeGridRef}
								className={PROJECT_GRID_CLASS}
								aria-busy={initialLoading || undefined}
								aria-label={initialLoading ? t("gallery.loading") : undefined}
							>
								{initialLoading
									? // 按实测列数铺满一行即可，不假装有多少个项目。
										Array.from({ length: columns }, (_, index) => (
											<GalleryCardSkeleton key={`skeleton-${index}`} />
										))
									: cards.slice(0, homeCount).map((card) => (
											<GalleryCard
												key={card.cwd}
												card={card}
												onOpen={() => openCard(card)}
												onContextMenu={(event) => openCardMenu(event, card)}
											/>
										))}
							</div>
						</section>
						{!initialLoading && cards.length === 0 ? (
							<p className="mt-8 text-center text-xs text-muted-foreground">{t("gallery.search.noMatch")}</p>
						) : null}

					</>
				)}
			</div>


			{menu ? (
				<CardContextMenu
					anchor={menu}
					onExport={(design) => void onExport(design)}
					onReveal={() => {
						const target = menu.card.cover.vetdPath;
						setMenu(null);
						void revealProject(target).catch((error: unknown) => {
							notify({ message: t("gallery.reveal.failed"), error });
						});
					}}
					onArchive={() => {
						setArchiveTarget(menu.card);
						setMenu(null);
					}}
					onClose={() => setMenu(null)}
				/>
			) : null}

			{creating ? (
				<CreateDesignDialog
					workspacePath={dockCwd ?? snapshot?.workspacePath ?? ""}
					busy={busy}
					onCreate={(name) => void onCreate(name)}
					onClose={() => setCreating(false)}
				/>
			) : null}

			{archiveTarget ? (
				<ConfirmDialog
					title={t("gallery.archive.title", { name: archiveTarget.name })}
					description={t("gallery.archive.description")}
					confirmLabel={t("gallery.archive.confirm")}
					cancelLabel={t("gallery.action.cancel")}
					danger
					onConfirm={() => void onArchive(archiveTarget)}
					onCancel={() => setArchiveTarget(null)}
				/>
			) : null}

			{dragging ? (
				<div className="pointer-events-none absolute inset-3 z-40 flex items-center justify-center rounded-xl border-2 border-dashed border-primary bg-primary/10">
					<span className="text-sm font-medium text-foreground">
						{t("gallery.import.dropHint", { ext: SHARE_EXTENSION })}
					</span>
				</div>
			) : null}
		</div>
	);
}
