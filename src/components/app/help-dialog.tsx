import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import {
  AppWindow,
  ArrowLeftToLine,
  Bot,
  Eye,
  ShieldCheck,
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
import { STATUSES, TYPES } from "@/lib/labels";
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
  { id: "overview", label: "项目总览", icon: LayoutDashboard },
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
          <OverviewSection />
          <AiSection />
          <KeysSection />
        </article>
      </Scroller>
    </>
  );
}

// ---- The sections ----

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
      <Points>
        <li>改进点会记录到主窗口当前打开的项目；点底栏的项目和模块，可以搜索、切换或直接新建。</li>
        <li>
          按 <K>Enter</K> 保存后，可以继续输入下一条。
        </li>
        <li>
          按 <K>Shift+Enter</K> 展开详情，写 Markdown 备注、贴 deeplink，和标题一起保存。
        </li>
        <li>点击窗口外部即可关闭，没保存的内容下次还在。</li>
      </Points>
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
        <li>删除的改进点进侧栏左下角的回收站，保留 30 天（设置 → 数据 可以改）。</li>
        <li>
          <K>Shift+Delete</K> 跳过回收站彻底删除，会先确认。
        </li>
        <li>
          回收站里：<K>Enter</K> 恢复，<K>Delete</K> 彻底删除，<K>Esc</K> 返回。
        </li>
      </Points>

      <Sub>细节</Sub>
      <Points quiet>
        <li>
          行内改名时：<K>Enter</K> 保存，<K>Esc</K> 放弃，<K>Shift+Enter</K> 保存并在下面新加一条；光标在中间时，后半段挪到新的那条。
        </li>
        <li>重新打开回到完成前的状态：之前在进行中，就回到进行中。跟着上级一起完成的子改进点，上级重新打开时一起撤回。</li>
        <li>删除上级时，子改进点上移一层，不会一起删除；恢复时放回原处，原来的上级不在了就放到项目最后。</li>
        <li>
          按住 <K>Shift</K> 时，删除按钮和右键菜单里的删除都变成彻底删除。
        </li>
        <li>点分区标题收起或展开；分区收起时也能拖到它的标题上。</li>
        <li>侧栏的模块可以拖动排序；项目默认按阶段和名称排，点「项目」旁边的排序按钮可以改成按名称或自定义，拖动项目会自动切到自定义。双击改名。</li>
      </Points>
    </Section>
  );
}

/** What to do, and how: the main moves of a section, one a row. */
function Actions({ rows }: { rows: [string, ReactNode][] }) {
  return (
    <dl className="grid grid-cols-[auto_1fr] items-center gap-x-6 gap-y-2.5 rounded-lg bg-card p-3.5 ring-1 ring-foreground/[0.07]">
      {rows.map(([what, how]) => (
        <Fragment key={what}>
          <dt className="text-muted-foreground">{what}</dt>
          <dd>{how}</dd>
        </Fragment>
      ))}
    </dl>
  );
}

/** A heading within a section. */
function Sub({ children }: { children: ReactNode }) {
  return <h3 className="-mb-1.5 pt-1 font-medium">{children}</h3>;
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
        合并后会多出一个父改进点，两条都放到它下面。父改进点的名字是第一条标题的前六个字加上「等 N 个改进点」，比如「修复登录按钮等 2
        个改进点」；子改进点有增减时数量会跟着变，自己改过名字后就不再自动改。合并错了点提示里的「撤销」或按 <K>Ctrl+Z</K>，两条放回原处。
      </span>
    </div>
  );
}

function DetailSection() {
  return (
    <Section id="detail" lead="选中改进点后，右侧显示详情，修改会自动保存。">
      <div className="flex flex-col gap-2.5">
        <Feature icon={Repeat} title="状态与定时">
          直接点选待办、定时、进行中或完成；设为定时后到时间会发桌面通知并高亮提醒，不会自动进入进行中，支持稍后提醒；下方的时间线记下创建、定时、开始、完成的时间和各段用时。
        </Feature>
        <Feature icon={Link2} title="链接">
          可以关联 AI 对话、网页或本地文件，按 <K>O</K> 打开。子改进点没有自己的链接时沿用上级的，可以在设置中关闭。在设置里选一个会话来源（Claude Code、Codex 或 codeg）后，可以直接「选择会话」，会话链接显示成图标和会话名。
        </Feature>
        <Feature icon={Copy} title="复制给 AI">
          按 <K>C</K> 复制标题和备注，有子改进点时附上它们的清单和各自的备注，粘贴给 AI 即可。
        </Feature>
        <Feature icon={NotebookPen} title="备注">
          支持 Markdown 格式。点「备注」右边的展开按钮进入沉浸式编辑（见「Markdown 备注」一节），按 <K>Esc</K> 关闭。
        </Feature>
        <Feature icon={ListChecks} title="选中多条时">
          显示「已选 N 条」和状态分布，可以一起改状态、类型、模块，复制、移到其他项目或删除；下面列出选中的条目，点一条只看它。
        </Feature>
      </div>
    </Section>
  );
}

function FlowSection() {
  return (
    <Section id="flow" lead="改进点之间可以设先后顺序：A 是 B 的前置，表示 B 要等 A 做完。它只是提示，不会自动改状态。">
      <div className="flex flex-col gap-2.5">
        <Feature icon={ArrowLeftToLine} title="前置 / 后续">
          详情里「前置」一行是这条要等的，「后续」一行是等这条的；点「添加」搜索同一个项目的改进点，悬停在一条上点 × 去掉。不能连自己的上级或子改进点，也不能绕成一圈。
        </Feature>
        <Feature icon={Hourglass} title="等待中">
          还有前置没完成时，队列里这一条后面显示沙漏，悬停看在等哪几条。照样可以开始或完成，由你决定。前置都完成的待办会列在总览的「可以开始」里。
        </Feature>
        <Feature icon={Workflow} title="流程图">
          在队列顶部切换到「流程图」。卡片是改进点，上级和它的子改进点合成一张卡片，子改进点一行一条。箭头从前置指向后续：前置没完成时是流动的虚线，完成后变成实线。默认不显示已完成的（连着线的照样显示），工具栏里可以打开。
        </Feature>
      </div>
      <Points>
        <li>拖动卡片移动位置，位置会记住；选中几条一起拖，只拖一张时会和别的卡片对齐。拖空白处框选，按住 <K>Ctrl</K> 加选。</li>
        <li>按住 <K>Space</K> 用左键拖动画布，右键或中键拖动也可以；右键单击空白处或连线弹出菜单；滚轮缩放（<K>Shift</K>+滚轮左右移动）；右下角可以回到 100% 或显示全部，左下角是操作说明。</li>
        <li>从一行右侧的圆点拉到另一条：那条等这条；从左侧圆点拉出：这条等那条。靠近就会吸过去，指针旁边写着松手后会怎样；拉到空白处松手，就在那里新建一条并自动连上；<K>Esc</K> 取消。</li>
        <li>双击空白处或按 <K>N</K> 在那里新建；<K>Shift+Enter</K> 保存后接着写下一条，自动排在它后面。</li>
        <li>点一下连线选中它，按 <K>Delete</K> 删除，悬停时中间也有删除按钮；删除后提示里可以撤回。</li>
      </Points>
      <Feature icon={Network} title="一键整理">
        按前后顺序重新排：前置在左、后续在右，没连线的排在下方。拖动、整理、连线、删线都可以 <K>Ctrl+Z</K> 撤回、<K>Ctrl+Y</K> 重做。
      </Feature>
    </Section>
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
        <li>
          在行首或空格后输入 <K>/</K> 弹出插入菜单：标题、列表、任务、引用、代码块、表格、分隔线、图片；继续输入可以筛选（中文、拼音首字母、英文都行），<K>Enter</K> 插入，<K>Esc</K> 关闭。
        </li>
        <li>
          <K>Ctrl+F</K> 查找，<K>Ctrl+H</K> 替换。输入 <K>(</K> <K>[</K> <K>`</K> 等会自动补上另一半；选中文字再输入它们，或 <K>*</K> <K>_</K> <K>~</K>，就把文字包起来。
        </li>
      </Points>
      <Feature icon={TextSelect} title="划词工具栏">
        用鼠标选中文字，上方会浮出工具栏：标题、粗体、斜体、删除线、行内代码、链接、引用、列表、任务、代码块。已有的格式会高亮，再点一次取消；按 <K>Esc</K> 收起。
      </Feature>
      <Feature icon={Images} title="图片">
        <K>Ctrl+V</K> 粘贴截图，或把图片文件拖进来；一次放几张会并排显示。从网页、Word 复制带图片的内容粘贴进来，格式和图片都会保留。点图片看大图：滚轮缩放、拖动平移、双击切换原始大小、<K>←</K>
        <K>→</K> 换一张。右键图片可以复制图片、打开文件夹位置。图片存在数据文件夹里；复制给 AI 时，图片换成本机路径。设置 → 数据 能看到用了多少空间，没人用的图片和文件 1 小时后自动清理。
      </Feature>
      <Feature icon={Paperclip} title="文件">
        在资源管理器里复制文件后 <K>Ctrl+V</K>，或把文件、文件夹拖进来，显示成文件卡片，点一下用默认应用打开。卡片上写着「已另存」（复制进了软件，原文件删了也不影响）或「原地」（只记位置）；默认另存，超过 20 MB 的文件和文件夹原地引用，设置 → 数据 可以改，右键卡片也能单独切换。
      </Feature>
      <Feature icon={Globe} title="网络图片">
        写成 <Code>![](https://…)</Code> 的网络图片先显示占位，不自动联网；点「加载」才显示，「保存到本地」下载进软件。
      </Feature>
      <Feature icon={Table} title="表格">
        光标不在表格里时显示成表格，点一格回到源码。在表格里 <K>Tab</K> <K>Shift+Tab</K> 跳到下一格、上一格并对齐列宽，行末 <K>Enter</K> 加一行，在空的最后一行再按 <K>Enter</K> 离开表格。
      </Feature>
      <Feature icon={Maximize2} title="沉浸式编辑">
        点详情里「备注」右边的展开按钮打开。顶栏可以直接改标题、状态、类型，复制给 AI，<K>Alt+PageUp</K> <K>Alt+PageDown</K> 切换上一条、下一条；左侧是大纲，点标题跳过去；标题旁的箭头收起一节；底部显示字数、行数和是否已保存。「排版」里调行宽、字号，打开专注模式（只突出正在写的段落）和打字机滚动（正在写的行保持在中间）；<K>F11</K> 铺满窗口。这些选择会记住。
      </Feature>
    </Section>
  );
}

function OverviewSection() {
  return (
    <Section id="overview" lead="在队列顶部切换到「总览」，查看项目进度。">
      <Points>
        <li>编写项目说明。</li>
        <li>查看各模块的进度和类型分布，点击可以跳到对应的队列。</li>
        <li>查看可以开始的（前置都完成了）、进行中的改进点和每天的完成记录。</li>
      </Points>
      <Feature icon={FolderOpen} title="绑定文件夹">
        为项目绑定本地文件夹后，可以一键打开；会话来源选了 Claude Code 或 Codex 时，文件夹左边还有它的图标，点一下就在这个文件夹里开一个新会话，等你写提示词。新建或编辑项目时选好文件夹，名称没填会用文件夹名，图标自动用项目自己的（比如 <Code>public/favicon.png</Code>、<Code>resources/icon.png</Code>）。
      </Feature>
      <Feature icon={Smile} title="图标">
        点侧栏里项目或模块的图标就能换，右键「编辑项目」「编辑模块」里也能改：内置图标、emoji 或一张本机图片。项目选「自动」就用文件夹里检测到的图标。
      </Feature>
      <Feature icon={Flag} title="项目阶段">
        每个项目有一个阶段：立项中、开发中、测试中、上线中、搁置中、完结，只由你自己切换。点项目名右边的阶段标签，或右键项目「阶段」就能改；总览里的「阶段历程」画出每个阶段用了多久。侧栏里项目图标右下角的小角标就是它的阶段；搁置中和完结的项目名字变灰。完结的项目收进侧栏底部的「已完结」，点一下展开。
      </Feature>
      <Feature icon={Search} title="搜索">
        点顶栏正中的「搜索或跳转…」，或在任何地方按 <Kbd>Ctrl+K</Kbd>，一处搜所有组织的项目、改进点（标题和备注）、组织和常用功能，<Kbd>Enter</Kbd> 直接打开或执行。可以打拼音或首字母，比如 qbxm 找到「全部项目」；输入 &gt; 只搜功能、# 只搜项目、@ 只搜组织。光标在备注里时 <Kbd>Ctrl+K</Kbd> 仍是插入链接。
      </Feature>
      <Feature icon={LayoutGrid} title="全部项目">
        点侧栏最上面的「全部项目」，一页看当前组织的所有项目，从上到下三块：项目（各阶段有几个，下面是每个项目的卡片）、节奏（近 28 天每天完成多少）、改进点（进度和所有项目里进行中 / 定时 / 待办 / 已完成的改进点，按项目分组，点一条跳到它的队列）。页头的「项目 / 节奏 / 改进点」直接跳到那一块。点一个阶段只看它，点待办 / 定时 / 进行中 / 完成换下面的清单，点卡片打开项目，右键卡片改阶段；<Kbd>Esc</Kbd> 返回。
      </Feature>
      <Feature icon={Wrench} title="杂务">
        装个软件、试个技术这类不属于任何项目的事，记到侧栏「全部项目」下面的「杂务」里。每个组织有一个，用法和项目一样：队列、模块、子改进点、前置、快速记录都能用；没有阶段，也不绑文件夹，不能删除，可以改名、换图标。「全部项目」不把它算成项目，但它的改进点算进节奏和改进点清单。一件事做大了，右键「移到其他项目」搬过去；删除组织时，它的杂务并进「个人」的杂务。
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
    <Section id="ai" lead="在 设置 → AI 接入 选好权限后，Claude Code、Codex 等 AI 编程软件可以通过 MCP 读取和修改 Vibe Atlas。默认关闭。">
      <div className="grid grid-cols-3 gap-2.5">
        <Feature icon={Eye} title="只读">
          看所有组织的项目、改进点、备注和总览，知道哪些正在进行。
        </Feature>
        <Feature icon={PenLine} title="可改内容">
          还能记改进点、改标题和备注、整理模块和前置、补充项目说明。
        </Feature>
        <Feature icon={ShieldCheck} title="完全">
          还能改状态、阶段和名称，把改进点移进回收站。
        </Feature>
      </div>
      <Sub>AI 连上后会先读到</Sub>
      <Points>
        <li>Vibe Atlas 的设计初衷：随手记下想法，一条条交给 AI，进度由你自己掌控。</li>
        <li>概念和规则：组织、项目、模块、改进点，状态和阶段的区别，子改进点和前置的区别。</li>
        <li>规矩：没有你的明确要求，不改状态、不打勾完成；新想法记成新的改进点；备注只追加；改完告诉你改了什么。</li>
      </Points>
      <Sub>你始终看得见、改得回</Sub>
      <Actions
        rows={[
          ["AI 改过的", <span key="m" className="flex items-center gap-1.5"><AiMark /> 队列、详情和项目说明旁会标出来，悬停看是哪个 AI、什么时候改的；你再改一次，标记就消失。</span>],
          ["正在编辑时", "你正在写的备注和项目说明，AI 改不了。"],
          ["删除", "AI 只能移进回收站，可以恢复。"],
          ["改动记录", "设置 → AI 接入 →「改动记录」按会话列出 AI 的每次改动，可以逐条撤回，也可以撤回一整次会话；之后又被改过的会先问你。"],
          ["连接状态", "设置 → AI 接入 里能看到连着哪些 AI、近 24 小时改了几次。"],
        ]}
      />
      <Sub>在 AI 软件里</Sub>
      <Actions
        rows={[
          ["开始下一条", "斜杠命令 /vibe-atlas:start_next：AI 列出可以开始的改进点让你挑，选定后标为进行中，整理成提示词开工。"],
          ["收尾", "斜杠命令 /vibe-atlas:wrap_up：AI 汇总这次对话改了什么，问你哪些标完成，把遗留问题记成改进点。"],
          ["链接对话", "让 AI 把当前对话链接到改进点，以后在 Vibe Atlas 里点它回到这次对话。"],
          ["截图", "AI 可以把本机的截图放进备注。"],
        ]}
      />
      <Tip>推荐用设置里给出的命令接入：AI 软件会启动 Vibe Atlas 程序本身来转接，Vibe Atlas 没开时会在托盘里静默启动。在绑定了文件夹的项目目录里工作时，AI 能自动认出是哪个项目。</Tip>
    </Section>
  );
}

/** How the help shows the mark of an AI change. */
function AiMark() {
  return (
    <span className="inline-flex shrink-0 items-center text-muted-foreground">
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

function Section({ id, lead, children }: { id: string; lead: string; children: ReactNode }) {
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

function Feature({ icon: Icon, title, children }: { icon: LucideIcon; title: string; children: ReactNode }) {
  return (
    <div className="flex gap-3 rounded-lg bg-card p-3.5 ring-1 ring-foreground/[0.07]">
      <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
      <div className="flex min-w-0 flex-col gap-1">
        <span className="font-medium">{title}</span>
        <span className="leading-relaxed text-muted-foreground">{children}</span>
      </div>
    </div>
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
