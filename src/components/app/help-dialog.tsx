import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import {
  AppWindow,
  ArrowLeftToLine,
  Bot,
  Check,
  ChevronRight,
  Combine,
  Copy,
  CornerDownRight,
  FileText,
  Flag,
  FolderOpen,
  Globe,
  Hourglass,
  Images,
  Keyboard,
  LayoutDashboard,
  LayoutGrid,
  Lightbulb,
  Link2,
  ListChecks,
  ListTodo,
  Maximize2,
  Minus,
  MousePointerClick,
  Network,
  NotebookPen,
  Paperclip,
  PanelRight,
  PenLine,
  Repeat,
  Rocket,
  Search,
  Settings,
  Slash,
  Smile,
  SquareCheck,
  Table,
  TextCursorInput,
  TextSelect,
  Workflow,
  Wrench,
  Zap,
  type LucideIcon,
} from "lucide-react";
import { acceleratorKeys } from "@/lib/keys";
import { MCP_ABILITIES, STAGES, STATUSES, TIERS, TYPES, tierAllows } from "@/lib/labels";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Kbd } from "@/components/ui/kbd";
import { Scroller } from "@/components/ui/scroller";
import { useAtlas } from "@/state/atlas";
import { closeHelp, showSettingsTab, useDialogs } from "@/state/dialogs";
import { TypeChip } from "./item-marks";
import { NAV_ITEM, NavColumn, NavIndicator, NavLabel } from "./side-nav";

const SECTIONS: { id: string; label: string; icon: LucideIcon }[] = [
  { id: "start", label: "开始使用", icon: Rocket },
  { id: "capture", label: "快速记录", icon: Zap },
  { id: "queue", label: "队列与状态", icon: ListTodo },
  { id: "detail", label: "改进点详情", icon: PanelRight },
  { id: "flow", label: "前置与流程图", icon: Workflow },
  { id: "markdown", label: "Markdown 备注", icon: FileText },
  { id: "project", label: "项目与总览", icon: LayoutDashboard },
  { id: "find", label: "找东西", icon: Search },
  { id: "ai", label: "AI 接入", icon: Bot },
  { id: "keys", label: "快捷键", icon: Keyboard },
];

/** 使用说明: a guide on the right, and on the left where you are in it. */
export function HelpDialog() {
  const open = useDialogs((s) => s.help);
  return (
    <Dialog open={open} onOpenChange={(o) => !o && closeHelp()}>
      <DialogContent className="flex h-[min(40rem,88vh)] gap-0 overflow-hidden p-0 sm:max-w-3xl">
        <HelpBody />
      </DialogContent>
    </Dialog>
  );
}

/** The room left over a section scrolled to. */
const SCROLL_MARGIN = 20;

function sectionIn(box: HTMLElement, id: string): HTMLElement | null {
  return box.querySelector<HTMLElement>(`[data-help="${id}"]`);
}

/** The dialog's content; it mounts each time the dialog opens. */
function HelpBody() {
  const scroller = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(SECTIONS[0]!.id);
  // While a click scrolls to a section, the scrolling does not move the highlight.
  const jumping = useRef(0);

  const jump = (id: string) => {
    const box = scroller.current;
    const el = box && sectionIn(box, id);
    if (!box || !el) return;
    setActive(id);
    window.clearTimeout(jumping.current);
    jumping.current = window.setTimeout(() => (jumping.current = 0), 700);
    const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    box.scrollTo({ top: el.offsetTop - SCROLL_MARGIN, behavior: reduce ? "auto" : "smooth" });
  };

  // The section the dialog opens at; the scroll then moves the highlight to it.
  useEffect(() => {
    const box = scroller.current;
    const at = useDialogs.getState().helpAt;
    const el = box && at ? sectionIn(box, at) : null;
    if (box && el) box.scrollTop = el.offsetTop - SCROLL_MARGIN;
  }, [scroller]);
  useEffect(() => () => window.clearTimeout(jumping.current), []);

  const onScroll = () => {
    const box = scroller.current;
    if (!box || jumping.current) return;
    let at = SECTIONS[0]!.id;
    if (box.scrollTop + box.clientHeight >= box.scrollHeight - 4) {
      at = SECTIONS[SECTIONS.length - 1]!.id;
    } else {
      for (const s of SECTIONS) {
        const el = sectionIn(box, s.id);
        if (el && el.offsetTop - box.scrollTop <= 64) at = s.id;
      }
    }
    setActive(at);
  };

  return (
    <>
      <NavColumn>
        <DialogHeader className="px-2.5 pt-1">
          <DialogTitle>使用说明</DialogTitle>
          <DialogDescription className="sr-only">Vibe Atlas 的用法和快捷键</DialogDescription>
        </DialogHeader>
        <nav aria-label="导览" className="flex flex-col gap-1.5">
          <NavLabel>导览</NavLabel>
          <div className="relative flex flex-col gap-0.5">
            <NavIndicator index={SECTIONS.findIndex((s) => s.id === active)} />
            {SECTIONS.map((s) => (
              <button
                key={s.id}
                type="button"
                className={NAV_ITEM}
                data-active={s.id === active}
                aria-current={s.id === active ? "location" : undefined}
                onClick={() => jump(s.id)}
              >
                <s.icon />
                {s.label}
              </button>
            ))}
          </div>
        </nav>
        <button type="button" className={cn(NAV_ITEM, "mt-auto")} onClick={() => showSettingsTab("general")}>
          <Settings />
          <span className="flex-1">设置</span>
          <span className="meta-mono opacity-70">Ctrl+,</span>
        </button>
      </NavColumn>
      <Scroller ref={scroller} onScroll={onScroll} always className="min-w-0 flex-1" viewportClassName="relative">
        <article className="selectable flex flex-col gap-10 px-8 pt-7 pb-10">
          <StartSection />
          <CaptureSection />
          <QueueSection />
          <DetailSection />
          <FlowSection />
          <MarkdownSection />
          <ProjectSection />
          <FindSection />
          <AiSection />
          <KeysSection />
        </article>
      </Scroller>
    </>
  );
}

// ---- The sections ----
//
// Each feature reads in three steps: one sentence of what it is for, then how
// to use it (a row a move, 「动作 → 按键或位置」), then its exceptions folded
// under 细节. One thing a line; names on the screen in <Ui>.

function StartSection() {
  return (
    <Section id="start" lead="Vibe Atlas 用组织、项目、模块、改进点四层来整理工作。">
      <div className="flex flex-wrap items-center gap-2">
        <Node title="组织" hint="个人或公司，左上角切换" />
        <ChevronRight className="size-4 text-muted-foreground" />
        <Node title="项目" hint="一个完整的项目" />
        <ChevronRight className="size-4 text-muted-foreground" />
        <Node title="模块" hint="项目的一部分，可选" />
        <ChevronRight className="size-4 text-muted-foreground" />
        <Node title="改进点" hint="一件要做的事" />
      </div>
      <ol className="grid grid-cols-2 gap-2.5">
        <Step n={1} title="记录改进点">
          按 <Accel of="shortcut" /> 打开快速记录，输入标题后按 <K>Enter</K>。
        </Step>
        <Step n={2} title="安排顺序">
          在待办和进行中拖动排序，排在上面的先做；拖到另一条上可以合并。
        </Step>
        <Step n={3} title="交给 AI">
          选中一条按 <K>C</K> 复制，粘贴到 AI 对话中。
        </Step>
        <Step n={4} title="标记进度">
          开始时按 <K>S</K>，完成后按 <K>D</K>。
        </Step>
      </ol>
    </Section>
  );
}

function CaptureSection() {
  return (
    <Section id="capture" lead="在任何软件中按快捷键，都能打开快速记录窗口。">
      <div className="flex items-center gap-3 rounded-lg bg-card p-3.5 ring-1 ring-foreground/[0.07]">
        <span className="text-muted-foreground">快捷键</span>
        <Accel of="shortcut" />
        <Button variant="outline" size="sm" className="ml-auto" onClick={() => showSettingsTab("general")}>
          <Settings />
          修改
        </Button>
      </div>
      <Actions
        rows={[
          [
            "保存",
            <>
              <K>Enter</K>，保存后可以继续输入下一条
            </>,
          ],
          [
            "写备注、贴链接",
            <>
              <K>Shift+Enter</K> 展开详情，写 Markdown 备注、贴 deeplink，和标题一起保存
            </>,
          ],
          ["记到哪个项目", "主窗口当前打开的项目"],
          ["换项目或模块", "点底栏的项目和模块：搜索、切换或直接新建"],
          ["关闭", "点击窗口外部；没保存的内容下次还在"],
        ]}
      />
    </Section>
  );
}

const STATUS_HINTS: Record<string, string> = {
  todo: "还没开始，拖动排序",
  scheduled: "设了开启时间，到点提醒",
  doing: "正在做，按开始的先后排",
  done: "做完了，默认收起",
};

function QueueSection() {
  return (
    <Section id="queue" lead="每个项目一个队列，改进点按状态分组展示。">
      <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
        {STATUSES.map((s) => (
          <div key={s.value} className="flex flex-col gap-1.5 rounded-lg bg-card p-3 ring-1 ring-foreground/[0.07]">
            <span className={cn("flex items-center gap-1.5 font-medium", s.text)}>
              <s.icon className="size-4" />
              {s.label}
            </span>
            <span className="text-xs text-muted-foreground">{STATUS_HINTS[s.value]}</span>
          </div>
        ))}
      </div>
      <Actions
        rows={[
          [
            "完成 / 重新打开",
            <>
              点行首圆圈，或按 <K>D</K>
            </>,
          ],
          [
            "开始 / 退回待办",
            <>
              <K>S</K>
            </>,
          ],
          [
            "新增",
            <>
              <K>N</K>，<K>Tab</K> 切换类型
            </>,
          ],
          ["打开详情", "单击"],
          [
            "改名",
            <>
              双击，或按 <K>Enter</K>
            </>,
          ],
          [
            "多选",
            <>
              <K>Ctrl</K> 单击加选，<K>Shift</K> 单击连选，或在空白处拖框
            </>,
          ],
          [
            "删除",
            <>
              <K>Delete</K> 进回收站，<K>Ctrl+Z</K> 撤销
            </>,
          ],
          ["更多操作", "右键单击改进点"],
          ["筛选", "队列顶部按状态、类型；侧栏按模块"],
        ]}
      />
      <div className="flex flex-wrap items-center gap-1.5">
        {TYPES.map((t) => (
          <TypeChip key={t.value} type={t.value} />
        ))}
        <span className="ml-1 text-muted-foreground">三种类型</span>
      </div>

      <Sub>拖动</Sub>
      <DropGuide />
      <Points>
        <li>拖到分区标题：改成那个状态。</li>
        <li>拖到侧栏的模块：改成那个模块，子改进点一起改。</li>
        <li>选中多条后拖动，整组一起移动。</li>
      </Points>

      <Sub>子改进点</Sub>
      <Points>
        <li>可以一层层往下套，每一条有自己的状态。</li>
        <li>
          点行首箭头或按 <K>←</K> <K>→</K> 收起、展开。
        </li>
        <li>上级完成时，没完成的子改进点一起完成。</li>
      </Points>

      <Sub>回收站</Sub>
      <Points>
        <li>
          删除的改进点进侧栏左下角的 <Ui>回收站</Ui>，保留 30 天（在 <Path to={["设置", "数据"]} /> 里可以改）。
        </li>
        <li>
          <K>Shift+Delete</K> 跳过回收站彻底删除，会先确认。
        </li>
        <li>
          回收站里：<K>Enter</K> 恢复，<K>Delete</K> 彻底删除，<K>Esc</K> 返回。
        </li>
      </Points>

      <More
        label="更多细节"
        items={[
          <>
            行内改名时：<K>Enter</K> 保存，<K>Esc</K> 放弃，<K>Shift+Enter</K> 保存并在下面新加一条。
          </>,
          <>
            行内改名时光标在中间，按 <K>Shift+Enter</K> 会把后半段挪到新的那条。
          </>,
          "重新打开回到完成前的状态：之前在进行中，就回到进行中。",
          "跟着上级一起完成的子改进点，上级重新打开时一起撤回。",
          "删除上级时，子改进点上移一层，不会一起删除。",
          "恢复上级时放回原处；原来的上级不在了，就放到项目最后。",
          <>
            按住 <K>Shift</K> 时，删除按钮和右键菜单里的删除都变成彻底删除。
          </>,
          "点分区标题收起或展开；分区收起时也能拖到它的标题上。",
          "侧栏的模块可以拖动排序；侧栏的项目和模块双击改名。",
          <>
            项目默认按阶段和名称排；点 <Ui>项目</Ui> 旁边的排序按钮，可以改成按名称或自定义。
          </>,
          "拖动项目排序时，自动切到自定义。",
        ]}
      />
    </Section>
  );
}

/** Where a row dragged onto another lands, drawn as three rows. */
function DropGuide() {
  const row = "relative flex h-9 items-center gap-2 rounded-md px-2.5";
  return (
    <div className="flex flex-col gap-3 rounded-lg bg-card p-3.5 ring-1 ring-foreground/[0.07]">
      <span className="font-medium">拖到另一条改进点上</span>
      <div className="flex flex-col gap-1.5">
        <div className={cn(row, "bg-muted/60")}>
          <span className="absolute -top-px right-2 left-2 h-0.5 rounded-full bg-primary" />
          <span className="min-w-0 flex-1 truncate">拖到上沿或下沿</span>
          <span className="text-xs text-muted-foreground">移到它前面或后面</span>
        </div>
        <div className={cn(row, "bg-muted/60")}>
          <span className="absolute right-2 -bottom-px left-7 h-0.5 rounded-full bg-primary" />
          <span className="min-w-0 flex-1 truncate">拖到下沿再往右移一点</span>
          <span className="text-xs text-muted-foreground">成为它的子改进点</span>
        </div>
        <div className={cn(row, "bg-primary/10 shadow-[inset_0_0_0_1.5px_var(--primary)]")}>
          <span className="min-w-0 flex-1 truncate">拖到中间</span>
          <span className="flex h-5 items-center gap-1 rounded-full bg-primary px-2 text-xs font-medium text-primary-foreground">
            <Combine className="size-3" />
            合并
          </span>
        </div>
        <div className={cn(row, "bg-primary/10 shadow-[inset_0_0_0_1.5px_var(--primary)]")}>
          <span className="min-w-0 flex-1 truncate">拖到已有子改进点的那一条中间</span>
          <span className="flex h-5 items-center gap-1 rounded-full bg-primary px-2 text-xs font-medium text-primary-foreground">
            <CornerDownRight className="size-3" />
            放入
          </span>
        </div>
      </div>
      <span className="leading-relaxed text-muted-foreground">
        合并后会多出一个父改进点，两条都放到它下面。合并错了，点提示里的 <Ui>撤销</Ui> 或按 <K>Ctrl+Z</K>，两条放回原处。
      </span>
      <More
        label="合并后的名字"
        items={[
          "父改进点的名字是第一条标题的前六个字加上「等 N 个改进点」，比如「修复登录按钮等 2 个改进点」。",
          "子改进点有增减时，数量会跟着变。",
          "自己改过名字后，就不再自动改。",
        ]}
      />
    </div>
  );
}

function DetailSection() {
  return (
    <Section id="detail" lead="选中改进点后，右侧显示详情，修改会自动保存。">
      <div className="flex flex-col gap-2.5">
        <Feature
          icon={Repeat}
          title="状态与定时"
          summary="直接点选待办、定时、进行中或完成。"
          rows={[
            ["定时", "到时间发桌面通知并高亮提醒，支持稍后提醒；不会自动进入进行中"],
            ["循环", "设定时的地方点「循环」，选每几小时、天、周或月，可以只在某段时间、只在工作日、每周几、每月几号或第几个周几，可以设到某天或共几次结束，也可以按完成时间往后算；完成一轮后回到定时，排到下一次，提示里可以撤销。最后一轮完成后真正完成；改回待办或关掉循环也会结束"],
            ["时间线", "记下创建、定时、开始、完成的时间和各段用时；循环的改进点还显示规则和已完成几轮"],
          ]}
        />
        <Feature
          icon={Link2}
          title="链接"
          summary="关联 AI 对话、网页或本地文件。"
          rows={[
            [
              "打开链接",
              <>
                <K>O</K>
              </>,
            ],
            [
              "选择会话",
              <>
                在 <Path to={["设置", "改进点"]} /> 选一个会话来源（Claude Code、Codex 或 codeg）后出现
              </>,
            ],
          ]}
          more={["会话链接显示成图标和会话名。", "子改进点没有自己的链接时沿用上级的，可以在设置中关闭。"]}
        />
        <Feature icon={Copy} title="复制给 AI" summary={<>按 <K>C</K> 复制标题和备注，粘贴给 AI 即可。</>}>
          开头带上项目名，绑定了文件夹时还有它的完整路径；有子改进点时，附上它们的清单和各自的备注。
        </Feature>
        <Feature icon={NotebookPen} title="备注" summary="支持 Markdown 格式。">
          点 <Ui>备注</Ui> 右边的展开按钮进入沉浸式编辑（见「Markdown 备注」一节），按 <K>Esc</K> 关闭。
        </Feature>
        <Feature
          icon={ListChecks}
          title="选中多条时"
          summary="显示「已选 N 条」和状态分布。"
          rows={[
            ["一起处理", "改状态、类型、模块，复制，移到其他项目，删除"],
            ["只看一条", "点下面列出的选中条目"],
          ]}
        />
      </div>
    </Section>
  );
}

function FlowSection() {
  return (
    <Section id="flow" lead="改进点之间可以设先后顺序：A 是 B 的前置，表示 B 要等 A 做完。它只是提示，不会自动改状态。">
      <div className="flex flex-col gap-2.5">
        <Feature
          icon={ArrowLeftToLine}
          title="前置 / 后续"
          summary={
            <>
              详情里 <Ui>前置</Ui> 是这条要等的，<Ui>后续</Ui> 是等这条的。
            </>
          }
          rows={[
            [
              "添加",
              <>
                点 <Ui>添加</Ui>，搜索同一个项目的改进点
              </>,
            ],
            ["去掉", "悬停在一条上，点 ×"],
          ]}
        >
          不能连自己的上级或子改进点，也不能绕成一圈。
        </Feature>
        <Feature
          icon={Hourglass}
          title="等待中"
          summary="还有前置没完成时，队列里这一条后面显示沙漏。"
          rows={[
            ["在等哪几条", "悬停沙漏"],
            ["开始或完成", "照样可以，由你决定"],
            [
              "可以开始",
              <>
                前置都完成的待办，列在总览的 <Ui>可以开始</Ui> 里
              </>,
            ],
          ]}
        />
        <Feature
          icon={Workflow}
          title="流程图"
          summary={
            <>
              在队列顶部切换到 <Ui>流程图</Ui>：卡片是改进点，箭头从前置指向后续。
            </>
          }
          rows={[
            ["一张卡片", "上级和它的子改进点合成一张，子改进点一行一条"],
            ["流动的虚线", "前置还没完成"],
            ["实线", "前置已完成"],
          ]}
          more={["默认不显示已完成的改进点，连着线的照样显示；工具栏里可以打开。"]}
        />
      </div>

      <Sub>在画布上</Sub>
      <Actions
        rows={[
          ["移动卡片", "拖动，位置会记住"],
          [
            "多选",
            <>
              拖空白处框选，按住 <K>Ctrl</K> 加选；选中几条可以一起拖
            </>,
          ],
          [
            "平移画布",
            <>
              按住 <K>Space</K> 用左键拖，或用右键、中键拖
            </>,
          ],
          [
            "缩放",
            <>
              滚轮；<K>Shift</K>+滚轮左右移动
            </>,
          ],
          [
            "新建",
            <>
              双击空白处，或按 <K>N</K>
            </>,
          ],
          [
            "接着写下一条",
            <>
              <K>Shift+Enter</K> 保存，下一条自动排在它后面
            </>,
          ],
          [
            "删除连线",
            <>
              点一下连线再按 <K>Delete</K>，或悬停点中间的删除按钮
            </>,
          ],
          ["右键菜单", "右键单击空白处或连线"],
          ["视图", "右下角回到 100% 或显示全部；左下角是操作说明"],
        ]}
      />
      <More items={["只拖一张卡片时，会和别的卡片对齐。", "删除连线后，提示里可以撤回。"]} />

      <LinkGuide />

      <Feature icon={Network} title="一键整理" summary="按前后顺序重新排：前置在左、后续在右，没连线的排在下方。">
        拖动、整理、连线、删线都可以 <K>Ctrl+Z</K> 撤回、<K>Ctrl+Y</K> 重做。
      </Feature>
    </Section>
  );
}

/** How a line drawn from a row's dot links two items, drawn as three small pictures. */
function LinkGuide() {
  return (
    <div className="flex flex-col gap-3 rounded-lg bg-card p-3.5 ring-1 ring-foreground/[0.07]">
      <span className="font-medium">拉线设前后</span>
      <div className="flex flex-col gap-1.5">
        <LinkRow how="从一行右侧的圆点拉到另一条" result="那条等这条">
          <MiniCard dot="right">这条</MiniCard>
          <LinkArrow />
          <MiniCard>那条</MiniCard>
        </LinkRow>
        <LinkRow how="从左侧的圆点拉到另一条" result="这条等那条">
          <MiniCard>那条</MiniCard>
          <LinkArrow />
          <MiniCard dot="left">这条</MiniCard>
        </LinkRow>
        <LinkRow how="拉到空白处松手" result="在那里新建一条，自动连上">
          <MiniCard dot="right">这条</MiniCard>
          <LinkArrow />
          <MiniCard fresh>新建</MiniCard>
        </LinkRow>
      </div>
      <span className="leading-relaxed text-muted-foreground">
        靠近就会吸过去，指针旁边写着松手后会怎样；<K>Esc</K> 取消。
      </span>
    </div>
  );
}

function LinkRow({ how, result, children }: { how: string; result: string; children: ReactNode }) {
  return (
    <div className="flex items-center gap-3 rounded-md bg-muted/60 px-2.5 py-2">
      <div aria-hidden className="flex w-40 shrink-0 items-center">
        {children}
      </div>
      <div className="flex min-w-0 flex-col">
        <span>{how}</span>
        <span className="text-xs text-muted-foreground">{result}</span>
      </div>
    </div>
  );
}

/** A card of the flow chart, small, with the dot a line is drawn from. */
function MiniCard({ dot, fresh, children }: { dot?: "left" | "right"; fresh?: boolean; children: ReactNode }) {
  return (
    <span
      className={cn(
        "relative flex h-6 items-center rounded px-2 text-xs",
        fresh ? "border border-dashed border-foreground/25 text-muted-foreground" : "bg-card ring-1 ring-foreground/10",
      )}
    >
      {dot && (
        <span
          className={cn(
            "absolute top-1/2 size-2 -translate-y-1/2 rounded-full bg-primary ring-2 ring-card",
            dot === "right" ? "-right-1" : "-left-1",
          )}
        />
      )}
      {children}
    </span>
  );
}

function LinkArrow() {
  return (
    <span className="mx-1.5 flex flex-1 items-center">
      <span className="h-px flex-1 bg-primary" />
      <ChevronRight className="-ml-1.5 size-3 text-primary" />
    </span>
  );
}

function MarkdownSection() {
  return (
    <Section id="markdown" lead="备注和项目说明支持 Markdown，输入时直接显示效果。">
      <div className="grid grid-cols-2 overflow-hidden rounded-lg ring-1 ring-foreground/[0.07]">
        <div className="flex flex-col gap-2 bg-muted/60 p-3.5">
          <span className="text-xs text-muted-foreground">输入</span>
          <pre className="font-mono text-xs leading-6 whitespace-pre-wrap">
            {"## 登录页\n- [x] 调整按钮颜色\n- [ ] **修复**输入框错位\n> 参考 `login.tsx`"}
          </pre>
        </div>
        <div className="flex flex-col gap-2 bg-card p-3.5">
          <span className="text-xs text-muted-foreground">显示</span>
          <div className="flex flex-col gap-1 leading-6">
            <span className="text-base font-semibold">登录页</span>
            <span className="flex items-center gap-1.5 text-muted-foreground line-through">
              <SquareCheck className="size-3.5 text-done" />
              调整按钮颜色
            </span>
            <span className="flex items-center gap-1.5">
              <span className="size-3.5 rounded-[3px] ring-1 ring-muted-foreground/60" />
              <span>
                <strong>修复</strong>输入框错位
              </span>
            </span>
            <span className="border-l-2 pl-2 text-muted-foreground">
              参考 <Code>login.tsx</Code>
            </span>
          </div>
        </div>
      </div>
      <Points>
        <li>支持标题、列表、任务框、链接、引用、代码块、表格等常用格式。</li>
        <li>点击任务框可以直接勾选。</li>
      </Points>
      <Actions
        rows={[
          [
            "查找 / 替换",
            <>
              <K>Ctrl+F</K> / <K>Ctrl+H</K>
            </>,
          ],
          [
            "自动补另一半",
            <>
              输入 <K>(</K> <K>[</K> <K>`</K> 等
            </>,
          ],
          [
            "把文字包起来",
            <>
              选中文字，再输入上面这些，或 <K>*</K> <K>_</K> <K>~</K>
            </>,
          ],
        ]}
      />
      <Feature
        icon={Slash}
        title="插入菜单"
        summary={
          <>
            在行首或空格后输入 <K>/</K> 弹出：标题、列表、任务、引用、代码块、表格、分隔线、图片。
          </>
        }
      >
        继续输入可以筛选，中文、拼音首字母、英文都行；<K>Enter</K> 插入，<K>Esc</K> 关闭。
      </Feature>
      <Feature
        icon={TextSelect}
        title="划词工具栏"
        summary="用鼠标选中文字，上方会浮出工具栏。"
        rows={[
          ["有哪些", "标题、粗体、斜体、删除线、行内代码、链接、引用、列表、任务、代码块"],
          ["取消格式", "已有的格式会高亮，再点一次取消"],
          [
            "收起",
            <>
              <K>Esc</K>
            </>,
          ],
        ]}
      />
      <Feature
        icon={Images}
        title="图片"
        summary={
          <>
            <K>Ctrl+V</K> 粘贴截图，或把图片文件拖进来；一次放几张会并排显示。
          </>
        }
        rows={[
          [
            "看大图",
            <>
              点图片：滚轮缩放、拖动平移、双击切换原始大小、<K>←</K> <K>→</K> 换一张
            </>,
          ],
          ["右键图片", "复制图片、打开文件夹位置"],
          ["从网页、Word 粘贴", "带图片的内容粘贴进来，格式和图片都保留"],
        ]}
        more={[
          "图片存在数据文件夹里；复制给 AI 时，图片换成本机路径。",
          <>
            在 <Path to={["设置", "数据"]} /> 能看到用了多少空间。
          </>,
          "没人用的图片和文件，1 小时后自动清理。",
        ]}
      />
      <Feature
        icon={Paperclip}
        title="文件"
        summary={
          <>
            在资源管理器里复制文件后 <K>Ctrl+V</K>，或把文件、文件夹拖进来，显示成文件卡片。
          </>
        }
        rows={[
          ["打开", "点一下卡片，用默认应用打开"],
          [<Ui key="c">已另存</Ui>, "复制进了软件，原文件删了也不影响"],
          [<Ui key="l">原地</Ui>, "只记位置"],
          ["单独切换", "右键卡片"],
        ]}
        more={[
          "默认另存；超过 20 MB 的文件和文件夹原地引用。",
          <>
            默认方式在 <Path to={["设置", "数据"]} /> 里改。
          </>,
        ]}
      />
      <Feature icon={Globe} title="网络图片" summary="写成网络地址的图片先显示占位，不自动联网。">
        比如 <Code>![](https://…)</Code>。点 <Ui>加载</Ui> 才显示，<Ui>保存到本地</Ui> 下载进软件。
      </Feature>
      <Feature
        icon={Table}
        title="表格"
        summary="光标不在表格里时显示成表格，点一格回到源码。"
        rows={[
          [
            "下一格 / 上一格",
            <>
              <K>Tab</K> / <K>Shift+Tab</K>，顺便对齐列宽
            </>,
          ],
          [
            "加一行",
            <>
              行末按 <K>Enter</K>
            </>,
          ],
          [
            "离开表格",
            <>
              在空的最后一行再按 <K>Enter</K>
            </>,
          ],
        ]}
      />
      <Feature
        icon={Maximize2}
        title="沉浸式编辑"
        summary={
          <>
            点详情里 <Ui>备注</Ui> 右边的展开按钮打开，<K>F11</K> 铺满窗口。
          </>
        }
        rows={[
          ["顶栏", "改标题、状态、类型，复制给 AI"],
          [
            "上一条 / 下一条",
            <>
              <K>Alt+PageUp</K> / <K>Alt+PageDown</K>
            </>,
          ],
          ["大纲", "在左侧，点标题跳过去；标题旁的箭头收起一节"],
          [
            <Ui key="t">排版</Ui>,
            "行宽、字号、专注模式、打字机滚动",
          ],
          ["底部", "字数、行数和是否已保存"],
        ]}
        more={["专注模式：只突出正在写的段落。", "打字机滚动：正在写的行保持在中间。", "这些选择会记住。"]}
      />
    </Section>
  );
}

function ProjectSection() {
  return (
    <Section
      id="project"
      lead={
        <>
          在队列顶部切换到 <Ui>总览</Ui>，查看项目进度。
        </>
      }
    >
      <Points>
        <li>编写项目说明。</li>
        <li>查看各模块的进度和类型分布，点击可以跳到对应的队列。</li>
        <li>查看可以开始的（前置都完成了）、进行中的改进点和每天的完成记录。</li>
      </Points>
      <Feature
        icon={Flag}
        title="项目阶段"
        summary="每个项目有一个阶段，只由你自己切换。"
        rows={[
          [
            "改阶段",
            <>
              点项目名右边的阶段标签，或右键项目 → <Ui>阶段</Ui>
            </>,
          ],
          [
            "看历程",
            <>
              总览里的 <Ui>阶段历程</Ui> 画出每个阶段用了多久
            </>,
          ],
        ]}
        more={[
          "侧栏里项目图标右下角的小角标，就是它的阶段。",
          "搁置中和完结的项目，名字变灰。",
          <>
            完结的项目收进侧栏底部的 <Ui>已完结</Ui>，点一下展开。
          </>,
        ]}
      >
        <StageRow />
      </Feature>
      <Feature
        icon={FolderOpen}
        title="绑定文件夹"
        summary="为项目绑定本地文件夹后，可以一键打开。"
        rows={[
          ["绑定", "新建或编辑项目时选好文件夹"],
          ["开新会话", "会话来源选了 Claude Code 或 Codex 时，文件夹左边有它的图标；点一下就在这个文件夹里开一个新会话，等你写提示词"],
        ]}
        more={[
          "名称没填时，用文件夹名。",
          <>
            图标自动用项目自己的，比如 <Code>public/favicon.png</Code>、<Code>resources/icon.png</Code>。
          </>,
        ]}
      />
      <Feature
        icon={Smile}
        title="图标"
        summary="内置图标、emoji 或一张本机图片。"
        rows={[
          ["换图标", "点侧栏里项目或模块的图标"],
          [
            "也可以",
            <>
              右键 <Ui>编辑项目</Ui> <Ui>编辑模块</Ui>
            </>,
          ],
        ]}
      >
        项目选 <Ui>自动</Ui> 就用文件夹里检测到的图标。
      </Feature>
    </Section>
  );
}

/** A project's six stages, as their tags. */
function StageRow() {
  return (
    <div className="flex flex-wrap items-center gap-1.5 py-0.5">
      {STAGES.map((s) => (
        <span
          key={s.value}
          className={cn("signal-chip inline-flex h-5 items-center gap-1 rounded-full px-2 text-xs font-medium text-foreground", s.chip)}
        >
          <s.icon className="size-3" />
          {s.label}
        </span>
      ))}
    </div>
  );
}

function FindSection() {
  return (
    <Section id="find" lead="不在某一个项目里的：搜索所有组织，一页看全部项目，以及不属于任何项目的杂务。">
      <Feature
        icon={Search}
        title="搜索"
        summary={
          <>
            点顶栏正中的 <Ui>搜索或跳转…</Ui>，或在任何地方按 <K>Ctrl+K</K>。
          </>
        }
        rows={[
          ["搜什么", "所有组织的项目、改进点（标题和备注）、组织和常用功能"],
          [
            "打开或执行",
            <>
              <K>Enter</K>
            </>,
          ],
          ["拼音", "打拼音或首字母，比如 qbxm 找到「全部项目」"],
          [
            <K key="f">&gt;</K>,
            "只搜功能",
          ],
          [<K key="p">#</K>, "只搜项目"],
          [<K key="o">@</K>, "只搜组织"],
        ]}
        more={[
          <>
            光标在备注里时，<K>Ctrl+K</K> 仍是插入链接。
          </>,
        ]}
      />
      <Feature
        icon={LayoutGrid}
        title="全部项目"
        summary={
          <>
            点侧栏最上面的 <Ui>全部项目</Ui>，一页看当前组织的所有项目，从上到下三块：
          </>
        }
        rows={[
          [
            "跳到一块",
            <>
              点页头的 <Ui>项目</Ui> <Ui>节奏</Ui> <Ui>改进点</Ui>
            </>,
          ],
          ["只看一个阶段", "点那个阶段"],
          ["换下面的清单", "点待办 / 定时 / 进行中 / 完成"],
          ["打开项目", "点卡片；右键卡片改阶段"],
          ["跳到改进点", "点清单里的一条，跳到它的队列"],
          [
            "返回",
            <>
              <K>Esc</K>
            </>,
          ],
        ]}
      >
        <div className="flex flex-wrap items-center gap-2 py-1 text-foreground">
          <Node title="项目" hint="各阶段几个，每个项目的卡片" />
          <ChevronRight className="size-4 text-muted-foreground" />
          <Node title="节奏" hint="近 28 天每天完成多少" />
          <ChevronRight className="size-4 text-muted-foreground" />
          <Node title="改进点" hint="进度和各状态的清单，按项目分组" />
        </div>
      </Feature>
      <Feature
        icon={Wrench}
        title="杂务"
        summary={
          <>
            装个软件、试个技术这类不属于任何项目的事，记到侧栏 <Ui>全部项目</Ui> 下面的 <Ui>杂务</Ui> 里。
          </>
        }
        more={[
          "没有阶段，也不绑文件夹。",
          "不能删除，可以改名、换图标。",
          "「全部项目」不把它算成项目，但它的改进点算进节奏和改进点清单。",
          "删除组织时，它的杂务并进「个人」的杂务。",
        ]}
      >
        每个组织有一个，用法和项目一样：队列、模块、子改进点、前置、快速记录都能用。一件事做大了，右键 <Ui>移到其他项目</Ui> 搬过去。
      </Feature>
    </Section>
  );
}

type KeyRow = [what: string, combos: string[]];

const KEY_GROUPS: { icon: LucideIcon; title: string; hint?: string; rows: KeyRow[] }[] = [
  {
    icon: AppWindow,
    title: "主窗口",
    rows: [
      ["新增改进点", ["N"]],
      ["上一条 / 下一条", ["↑ ↓", "K J"]],
      ["连续多选", ["Shift+↑ ↓"]],
      ["全选", ["Ctrl+A"]],
      ["取消选择", ["Esc"]],
      ["撤销上一次删除或合并", ["Ctrl+Z"]],
      ["设置", ["Ctrl+,"]],
      ["使用说明", ["F1"]],
      ["收起 / 展开侧栏", ["Ctrl+\\"]],
      ["搜索或跳转", ["Ctrl+K"]],
    ],
  },
  {
    icon: MousePointerClick,
    title: "选中的改进点",
    rows: [
      ["完成 / 重新打开", ["D"]],
      ["开始 / 退回待办", ["S"]],
      ["复制给 AI", ["C", "Ctrl+C"]],
      ["打开链接", ["O"]],
      ["编辑标题", ["Enter", "E"]],
      ["改成子改进点 / 移到上一级", ["Tab", "Shift+Tab"]],
      ["收起子改进点 / 回到上级", ["←"]],
      ["展开子改进点 / 进入第一条", ["→"]],
      ["删除到回收站", ["Delete"]],
      ["彻底删除（不进回收站）", ["Shift+Delete"]],
    ],
  },
  {
    icon: Workflow,
    title: "流程图",
    hint: "选中的改进点和队列一样，可以用上面的按键",
    rows: [
      ["在画布中间新建", ["N"]],
      ["选中全部改进点", ["Ctrl+A"]],
      ["删除选中的连线", ["Delete"]],
      ["按住拖动画布（配合左键）", ["Space"]],
      ["取消正在拉的线", ["Esc"]],
      ["撤回 / 重做", ["Ctrl+Z", "Ctrl+Y"]],
      ["保存新建的一条 / 保存并接着写下一条", ["Enter", "Shift+Enter"]],
    ],
  },
  {
    icon: TextCursorInput,
    title: "队列输入框",
    rows: [
      ["新增", ["Enter"]],
      ["展开详情（备注和链接）", ["Shift+Enter"]],
      ["在详情里保存", ["Ctrl+Enter"]],
      ["选择会话（设置了会话来源时）", ["Ctrl+L"]],
      ["切换类型", ["Tab", "Shift+Tab"]],
      ["返回标题 / 收起空的详情", ["Esc"]],
    ],
  },
  {
    icon: Zap,
    title: "快速记录窗口",
    rows: [
      ["保存", ["Enter"]],
      ["展开详情（备注和链接）", ["Shift+Enter"]],
      ["在详情里保存", ["Ctrl+Enter"]],
      ["切换类型", ["Tab", "Shift+Tab"]],
      ["切换组织", ["Ctrl+O"]],
      ["搜索或新建项目", ["Ctrl+P"]],
      ["搜索或新建模块", ["Ctrl+M"]],
      ["选择会话（设置了会话来源时）", ["Ctrl+L"]],
      ["轮换项目", ["↑ ↓"]],
      ["轮换模块", ["Ctrl+↑ ↓"]],
      ["返回标题 / 关闭", ["Esc"]],
    ],
  },
  {
    icon: PenLine,
    title: "Markdown 编辑器",
    rows: [
      ["粗体", ["Ctrl+B"]],
      ["斜体", ["Ctrl+I"]],
      ["行内代码", ["Ctrl+E"]],
      ["删除线", ["Ctrl+Shift+X"]],
      ["插入链接", ["Ctrl+K"]],
      ["插入菜单", ["/"]],
      ["查找 / 替换", ["Ctrl+F", "Ctrl+H"]],
      ["缩进 / 取消缩进", ["Tab", "Shift+Tab"]],
      ["撤销", ["Ctrl+Z"]],
      ["重做", ["Ctrl+Y", "Ctrl+Shift+Z"]],
    ],
  },
  {
    icon: Maximize2,
    title: "沉浸式编辑",
    rows: [
      ["上一条 / 下一条", ["Alt+PageUp", "Alt+PageDown"]],
      ["铺满窗口", ["F11"]],
      ["收起 / 展开这一节", ["Ctrl+Shift+[", "Ctrl+Shift+]"]],
      ["关闭", ["Esc"]],
    ],
  },
];

function AiSection() {
  return (
    <Section
      id="ai"
      lead={
        <>
          在 <Path to={["设置", "AI 接入"]} /> 选好权限后，Claude Code、Codex 等 AI 编程软件可以通过 CLI + Skill 或 MCP 读写项目。两种方式共用权限，默认关闭。
        </>
      }
    >
      <TierMatrix />

      <Sub>AI 连上后会先读到</Sub>
      <Actions
        rows={[
          ["设计初衷", "随手记下想法，一条条交给 AI，进度由你自己掌控"],
          ["概念和规则", "组织、项目、模块、改进点；状态和阶段的区别；子改进点和前置的区别"],
          [
            "规矩",
            <Points key="r">
              <li>没有你的明确要求，不改状态、不打勾完成</li>
              <li>新想法记成新的改进点</li>
              <li>备注默认追加，替换时须核对版本</li>
              <li>改完告诉你改了什么</li>
            </Points>,
          ],
        ]}
      />

      <Sub>你始终看得见、改得回</Sub>
      <Actions
        rows={[
          [
            "AI 改过的",
            <span key="m" className="flex items-start gap-1.5">
              <AiMark />
              <span>
                队列、详情和项目说明旁会标出来，悬停看是哪个 AI、什么时候改的。你再改一次，标记就消失。
              </span>
            </span>,
          ],
          ["正在编辑时", "你正在写的备注和项目说明，AI 改不了"],
          ["删除", "AI 只能移进回收站，可以恢复"],
          [
            "改动记录",
            <>
              在 <Path to={["设置", "AI 接入", "改动记录"]} />：按会话列出 AI 的每次改动，可以逐条撤回，也可以撤回一整次会话
            </>,
          ],
          [
            "连接状态",
            <>
              在 <Path to={["设置", "AI 接入"]} /> 查看 MCP 连接、最近调用和近 24 小时的改动次数
            </>,
          ],
        ]}
      />
      <More items={["撤回时，如果那里之后又被改过，会先问你。"]} />

      <Sub>在 AI 软件里</Sub>
      <Actions
        rows={[
          [
            "开始下一条",
            <>
              用 <Code>vibe-atlas next</Code> 或 Claude Code 的 <Code>/vibe-atlas:start_next</Code> 列出能做的改进点，由你选定后再开始
            </>,
          ],
          [
            "收尾",
            <>
              用 <Code>vibe-atlas wrap-up</Code> 或 Claude Code 的 <Code>/vibe-atlas:wrap_up</Code> 汇总这次对话的改动，由你决定哪些标完成
            </>,
          ],
          ["链接对话", "让 AI 把当前对话链接到改进点，以后在 Vibe Atlas 里点它回到这次对话"],
          ["截图", "AI 可以把本机的截图放进备注"],
        ]}
      />

      <Sub>接入</Sub>
      <Points>
        <li>CLI + Skill 适合能执行命令的 AI 软件。在设置中把命令目录加入 PATH，安装对应的 Skill，重新打开 AI 软件。</li>
        <li>使用 MCP 时，按设置页的提示复制接入命令或配置。已有 MCP 配置可以继续使用。</li>
        <li>CLI 没有识别出对话时，沿用 <Code>vibe-atlas context --json</Code> 建议的 <Code>--session</Code> 名称，以便收尾和一起撤回。</li>
        <li>Vibe Atlas 没开时，会在托盘里静默启动。</li>
        <li>在绑定了文件夹的项目目录里工作时，AI 能自动认出是哪个项目。</li>
      </Points>
    </Section>
  );
}

/** What each tier lets AI apps do: the abilities down, the tiers across. */
function TierMatrix() {
  const tiers = TIERS.filter((t) => t.value !== "off");
  return (
    <div className="overflow-hidden rounded-lg bg-card ring-1 ring-foreground/[0.07]">
      <table className="w-full">
        <thead className="border-b bg-muted/40">
          <tr>
            <th scope="col" className="px-3.5 py-2 text-left font-medium">
              权限
            </th>
            {tiers.map((t) => (
              <th key={t.value} scope="col" className="w-[4.5rem] px-1 py-2 font-medium">
                <span className="flex flex-col items-center gap-0.5 text-xs">
                  <t.icon className="size-3.5 text-muted-foreground" />
                  {t.label}
                </span>
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y">
          {MCP_ABILITIES.map((a) => (
            <tr key={a.label}>
              <th scope="row" className="px-3.5 py-2 text-left font-normal">
                {a.label}
              </th>
              {tiers.map((t) =>
                tierAllows(t.value, a.need) ? (
                  <td key={t.value} className="px-1 py-2">
                    <Check className="mx-auto size-4 text-done" />
                    <span className="sr-only">能</span>
                  </td>
                ) : (
                  <td key={t.value} className="px-1 py-2">
                    <Minus className="mx-auto size-4 text-muted-foreground/40" />
                    <span className="sr-only">不能</span>
                  </td>
                ),
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** How the help shows the mark of an AI change. */
function AiMark() {
  return (
    <span className="inline-flex shrink-0 items-center pt-0.5 text-muted-foreground">
      <Bot className="size-3.5" />
    </span>
  );
}

function KeysSection() {
  return (
    <Section id="keys" lead="全局快捷键（快速记录、老板键）可以在设置中修改，软件内的快捷键不能修改。">
      <KeyCard icon={Globe} title="全局" hint="在任何软件中">
        <KeyLine what="打开快速记录">
          <Accel of="shortcut" />
        </KeyLine>
        <KeyLine what="老板键：立刻隐藏所有窗口，再按一次主窗口回来">
          <Accel of="bossKey" />
        </KeyLine>
      </KeyCard>
      {KEY_GROUPS.map((g) => (
        <KeyCard key={g.title} icon={g.icon} title={g.title} hint={g.hint}>
          {g.rows.map(([what, combos]) => (
            <KeyLine key={what} what={what}>
              {combos.map((c, i) => (
                <span key={c} className="flex items-center gap-1.5">
                  {i > 0 && <span className="text-xs text-muted-foreground/70">/</span>}
                  <Combo combo={c} />
                </span>
              ))}
            </KeyLine>
          ))}
        </KeyCard>
      ))}
      <Tip>输入文字时，单键快捷键不会生效。</Tip>
    </Section>
  );
}

// ---- The pieces ----

function Section({ id, lead, children }: { id: string; lead: ReactNode; children: ReactNode }) {
  const s = SECTIONS.find((x) => x.id === id)!;
  return (
    <section data-help={id} aria-labelledby={`help-${id}`} className="flex flex-col gap-4">
      <header className="flex flex-col gap-2">
        <h2 id={`help-${id}`} className="flex items-center gap-2.5 text-lg leading-tight font-semibold">
          <span className="grid size-8 shrink-0 place-items-center rounded-lg bg-muted ring-1 ring-foreground/[0.06]">
            <s.icon className="size-4" />
          </span>
          {s.label}
        </h2>
        <p className="leading-relaxed text-muted-foreground">{lead}</p>
      </header>
      {children}
    </section>
  );
}

/** A heading within a section. */
function Sub({ children }: { children: ReactNode }) {
  return <h3 className="-mb-1.5 pt-1 font-medium">{children}</h3>;
}

function Node({ title, hint }: { title: string; hint: string }) {
  return (
    <span className="flex flex-col rounded-lg bg-card px-3 py-2 ring-1 ring-foreground/[0.07]">
      <span className="font-medium">{title}</span>
      <span className="text-xs text-muted-foreground">{hint}</span>
    </span>
  );
}

function Step({ n, title, children }: { n: number; title: string; children: ReactNode }) {
  return (
    <li className="flex flex-col gap-1.5 rounded-lg bg-card p-3.5 ring-1 ring-foreground/[0.07]">
      <span className="flex items-center gap-2 font-medium">
        <span className="meta-mono grid size-5 place-items-center rounded-full bg-foreground text-background">{n}</span>
        {title}
      </span>
      <span className="text-xs leading-relaxed text-muted-foreground">{children}</span>
    </li>
  );
}

/** A list of points; quiet ones, the details, smaller and fainter. */
function Points({ quiet, children }: { quiet?: boolean; children: ReactNode }) {
  return (
    <ul
      className={cn(
        "flex flex-col gap-2 leading-relaxed [&>li]:relative [&>li]:pl-4 [&>li]:before:absolute [&>li]:before:top-[0.6em] [&>li]:before:left-0.5 [&>li]:before:size-1.5 [&>li]:before:rounded-full [&>li]:before:bg-muted-foreground/50",
        quiet && "gap-1.5 text-xs text-muted-foreground [&>li]:before:size-1 [&>li]:before:bg-muted-foreground/40",
      )}
    >
      {children}
    </ul>
  );
}

type ActionRow = [what: ReactNode, how: ReactNode];

/**
 * What to do, and how: the moves of a section or a feature, one a row. Bare,
 * inside a feature's card, without a card of its own.
 */
function Actions({ rows, bare }: { rows: ActionRow[]; bare?: boolean }) {
  return (
    <dl
      className={cn(
        "grid grid-cols-[auto_1fr] items-baseline gap-x-6 gap-y-2.5",
        bare ? "mt-1.5 gap-x-5 gap-y-2 border-t border-foreground/[0.06] pt-2.5" : "rounded-lg bg-card p-3.5 ring-1 ring-foreground/[0.07]",
      )}
    >
      {rows.map(([what, how], i) => (
        <Fragment key={i}>
          <dt className="text-muted-foreground">{what}</dt>
          <dd className="min-w-0">{how}</dd>
        </Fragment>
      ))}
    </dl>
  );
}

/**
 * A feature in a card: what it is for in a sentence, a few words more in
 * children, how to use it in rows, and its exceptions folded under more.
 */
function Feature({
  icon: Icon,
  title,
  summary,
  rows,
  more,
  children,
}: {
  icon: LucideIcon;
  title: string;
  summary?: ReactNode;
  rows?: ActionRow[];
  more?: ReactNode[];
  children?: ReactNode;
}) {
  return (
    <div className="flex gap-3 rounded-lg bg-card p-3.5 ring-1 ring-foreground/[0.07]">
      <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <span className="font-medium">{title}</span>
        {summary && <p className="leading-relaxed">{summary}</p>}
        {children && <div className="leading-relaxed text-muted-foreground">{children}</div>}
        {rows && <Actions rows={rows} bare />}
        {more && <More items={more} />}
      </div>
    </div>
  );
}

/** The exceptions and fine print of a feature, folded until asked for. */
function More({ label = "细节", items }: { label?: string; items: ReactNode[] }) {
  return (
    <details className="help-more group/more">
      <summary className="flex w-fit cursor-pointer list-none items-center gap-1 rounded-sm pt-1 text-xs text-muted-foreground transition-colors select-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none [&::-webkit-details-marker]:hidden">
        <ChevronRight className="size-3.5 transition-transform duration-200 group-open/more:rotate-90 motion-reduce:transition-none" />
        {label}
      </summary>
      <div className="pt-2">
        <Points quiet>
          {items.map((item, i) => (
            <li key={i}>{item}</li>
          ))}
        </Points>
      </div>
    </details>
  );
}

function Tip({ children }: { children: ReactNode }) {
  return (
    <p className="flex gap-2.5 rounded-lg bg-muted/70 p-3 text-xs leading-relaxed text-muted-foreground">
      <Lightbulb className="mt-px size-3.5 shrink-0 text-feature" />
      <span>{children}</span>
    </p>
  );
}

function KeyCard({ icon: Icon, title, hint, children }: { icon: LucideIcon; title: string; hint?: string; children: ReactNode }) {
  return (
    <div className="overflow-hidden rounded-lg bg-card ring-1 ring-foreground/[0.07]">
      <div className="flex items-center gap-2 border-b bg-muted/40 px-3.5 py-2 font-medium">
        <Icon className="size-4 text-muted-foreground" />
        {title}
        {hint && <span className="text-xs font-normal text-muted-foreground">{hint}</span>}
      </div>
      <div className="divide-y">{children}</div>
    </div>
  );
}

function KeyLine({ what, children }: { what: string; children: ReactNode }) {
  return (
    <div className="flex min-h-10 items-center gap-3 px-3.5 py-1.5">
      <span className="min-w-0 flex-1">{what}</span>
      <span className="flex shrink-0 flex-wrap items-center justify-end gap-1.5">{children}</span>
    </div>
  );
}

/** A key, written in the text. */
function K({ children }: { children: ReactNode }) {
  return <Kbd className="mx-0.5 align-[1px] text-foreground ring-1 ring-foreground/10">{children}</Kbd>;
}

/** A name on the screen — a button, a tab, a menu item — written in the text. */
function Ui({ children }: { children: ReactNode }) {
  return <span className="mx-0.5 rounded-[4px] bg-foreground/[0.07] px-1 py-px font-medium text-foreground">{children}</span>;
}

/** Where to go on the screen, as 设置 → 数据. */
function Path({ to }: { to: string[] }) {
  return (
    <>
      {to.map((p, i) => (
        <Fragment key={p}>
          {i > 0 && <span className="text-muted-foreground">→</span>}
          <Ui>{p}</Ui>
        </Fragment>
      ))}
    </>
  );
}

/** Keys pressed together, as "Ctrl+Shift+X"; "↑ ↓" is either of two keys. */
function Combo({ combo }: { combo: string }) {
  return (
    <span className="inline-flex items-center gap-1">
      {combo.split(/[+ ]/).map((k, i) => (
        <Kbd key={i} className="h-6 min-w-6 px-1.5 text-foreground ring-1 ring-foreground/10">
          {k}
        </Kbd>
      ))}
    </span>
  );
}

/** A global shortcut, quick capture's or the boss key, as set now. */
function Accel({ of }: { of: "shortcut" | "bossKey" }) {
  const shortcut = useAtlas((s) => s.settings?.[of]);
  if (shortcut === undefined) return null;
  if (!shortcut) return <span className="text-xs text-muted-foreground">未设置</span>;
  return (
    <span className="inline-flex items-center gap-1 align-[1px]">
      {acceleratorKeys(shortcut).map((k, i) => (
        <Kbd key={i} className="text-foreground ring-1 ring-foreground/10">
          {k}
        </Kbd>
      ))}
    </span>
  );
}

function Code({ children }: { children: ReactNode }) {
  return <code className="rounded bg-muted px-1 py-px font-mono text-[0.85em] text-foreground">{children}</code>;
}
