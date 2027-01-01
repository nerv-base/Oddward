import type { HTMLAttributes, KeyboardEvent, PointerEvent } from 'react';
import { memo, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { motion } from 'motion/react';
import { AnimatedGroup, useReduced } from './movement';
import { Accordion, Question } from './Accordion';
import { Benchmark } from './Benchmark';
import { guide, packages, release, source, version } from './links';
import { symbol, covers } from './assets';

// 唱片的沟槽和反光只画一次。抽出时转动纸标，反光方向始终跟随光源。
function engrave(canvas: HTMLCanvasElement) {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const tokens = getComputedStyle(document.documentElement);
  const color = (name: string) => tokens.getPropertyValue(name).trim();
  const ink = color('--vinyl');
  const light = color('--vinyl-light');
  ctx.reset();
  ctx.translate(500, 500);
  ctx.beginPath();
  ctx.arc(0, 0, 500, 0, Math.PI * 2);
  ctx.clip();
  ctx.fillStyle = ink;
  ctx.fillRect(-500, -500, 1000, 1000);
  const sheen = ctx.createConicGradient(-0.56, 0, 0);
  for (let i = 0; i <= 360; i++) {
    const rad = i * Math.PI / 180;
    const sharp = Math.abs(Math.cos(rad));
    const broad = Math.abs(Math.sin(rad - 0.15));
    const amount = 0.018 + Math.pow(sharp, 16) * 0.19 + Math.pow(sharp, 3) * 0.09 + Math.pow(broad, 36) * 0.10;
    sheen.addColorStop(i / 360, 'rgba(' + light + ', ' + amount + ')');
  }
  ctx.fillStyle = sheen;
  ctx.fillRect(-500, -500, 1000, 1000);
  const groove = (radius: number, stroke: string, alpha: number, width: number) => {
    ctx.beginPath();
    ctx.arc(0, 0, radius, 0, Math.PI * 2);
    ctx.lineWidth = width;
    ctx.strokeStyle = stroke;
    ctx.globalAlpha = alpha;
    ctx.stroke();
  };
  const highlight = 'rgb(' + light + ')';
  for (let r = 196; r < 488; r += 3) {
    const edge = (r - 196) % 57 === 0;
    groove(r, ink, edge ? 0.87 : 0.44, edge ? 4 : 1.3);
    groove(r + 1.4, highlight, 0.065 + Math.sin(r * 0.49) * 0.05, 0.86);
  }
  for (const r of [162, 167, 184, 490, 496]) groove(r, highlight, 0.18, 1.8);
  groove(499, ink, 1, 4);
}

function Download() {
  const [open, setOpen] = useState(false);
  const container = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (!open) return;
    function outside(event: FocusEvent | globalThis.PointerEvent) {
      if (event.target instanceof Node && !container.current?.contains(event.target)) setOpen(false);
    }
    document.addEventListener('pointerdown', outside);
    document.addEventListener('focusin', outside);
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('focusin', outside);
    };
  }, [open]);
  function closeOnEscape(event: KeyboardEvent) {
    if (event.key !== 'Escape') return;
    setOpen(false);
    trigger.current?.focus();
  }
  return (
          <div className="download" ref={container} onKeyDown={closeOnEscape}>
            <a className="primary" href={packages.setup}><svg aria-hidden="true"><use href="#windows"/></svg>下载 Windows 版</a>
            <button className="choose" aria-label="选择其他下载版本" aria-controls="packages" ref={trigger} aria-expanded={open} onClick={() => setOpen(!open)}><svg aria-hidden="true"><use href="#next"/></svg></button>
            <div id="packages" hidden={!open} onClick={() => setOpen(false)}>
              <a href={packages.setup}>Windows 10 / 11 <span>x64 · EXE</span></a>
              <a href={packages.appImage}>Linux <span>x86_64 · AppImage</span></a>
              <a href={packages.deb}>Debian / Ubuntu <span>DEB</span></a>
              <a href={packages.rpm}>Fedora <span>RPM</span></a>
              <a href={packages.archive}>Linux 压缩包 <span>tar.gz</span></a>
              <a href={release}>GitHub 备用下载 <svg aria-hidden="true"><use href="#external"/></svg></a>
              <a href={source + 'README.md#linux-原生支持'}>Linux 启动游戏需要 Proton <svg aria-hidden="true"><use href="#external"/></svg></a>
            </div>
          </div>
  );
}

const levels = [26, 50, 87, 48, 100, 72, 48, 63, 33, 17];
function play(element: Element | null, frames: Keyframe[], duration: number,
  easing = 'cubic-bezier(.22,1,.36,1)', options: KeyframeAnimationOptions = {}) {
  if (!element) return;
  element.getAnimations().filter(a => a.id === 'tuning').forEach(a => a.cancel());
  element.animate(frames, {id: 'tuning', duration, easing, ...options});
}

export function Hero({ onTour }: { onTour: () => void }) {
  const [selected, setSelected] = useState(0);
  const current = covers[selected];
  const disc = useRef<HTMLSpanElement>(null);
  const vinyl = useRef<HTMLCanvasElement>(null);
  const label = useRef<HTMLSpanElement>(null);
  const dial = useRef<HTMLSpanElement>(null);
  const wave = useRef<HTMLSpanElement>(null);
  const sleeve = useRef<HTMLSpanElement>(null);
  const swipe = useRef({start: 0, moved: false});
  const reduced = useReduced();
  const turn = useRef(0);
  useLayoutEffect(() => { if (vinyl.current) engrave(vinyl.current); }, []);

  function tune(step: number, first = false) {
    if (reduced || !wave.current) return;
    play(vinyl.current, [{ transform: 'rotate(' + -step * (first ? 190 : 104) + 'deg)' }, { transform: 'none' }], first ? 1700 : 950);
    play(dial.current, [
      { transform: 'rotate(' + (18 - step * 115) + 'deg)', opacity: .15 },
      { transform: 'rotate(18deg)', opacity: 1 },
    ], first ? 1480 : 800);
    play(label.current, [{ transform: 'rotate(' + -step * 230 + 'deg)' }, { transform: 'none' }], first ? 1500 : 820);
    Array.from(wave.current.children).forEach((bar, index) => {
      const order = step > 0 ? index : levels.length - index - 1;
      play(bar, [1, .24, 1.44, .68, 1].map(scale => ({ transform: 'scaleY(' + scale + ')' })),
        660, 'ease-in-out', {delay: order * 42 + (first ? 380 : 0), iterations: first ? 3 : 1});
    });
  }

  useLayoutEffect(() => {
    if (reduced) {
      document.getAnimations().filter(animation => animation.id === 'tuning').forEach(animation => animation.cancel());
      return;
    }
    const step = turn.current;
    const ease = 'cubic-bezier(.65,0,.35,1)';
    if (!step) {
      play(disc.current, [
        {transform:'translateX(-51%)'}, {transform:'translateX(-51%)', offset:.2},
        {transform:'translateX(3%)', offset:.78}, {transform:'none'},
      ], 1280, ease);
      tune(1, true);
      return;
    }
    play(sleeve.current, [
      {transform:'none'}, {transform:'translate(-4%,-5%) rotate(' + -step * 5 + 'deg)', offset:.4}, {transform:'none'},
    ], 660, ease);
    play(sleeve.current?.querySelector('.current') ?? null, [
      {clipPath:step > 0 ? 'inset(0 0 0 100%)' : 'inset(0 100% 0 0)'}, {clipPath:'inset(0)'},
    ], 520);
    play(disc.current, [{transform:'none'}, {transform:'translateX(-32%)', offset:.38}, {transform:'none'}],720,ease);
    tune(step);
  }, [selected, reduced]);

  function flip(step: number) {
    turn.current = step;
    setSelected(index => (index + step + covers.length) % covers.length);
  }
  function swipeStart(event: PointerEvent<HTMLButtonElement>) {
    if (event.button !== 0 || !event.isPrimary) return;
    swipe.current = {start:event.clientX, moved:false};
    event.currentTarget.setPointerCapture(event.pointerId);
  }
  function swipeEnd(event: PointerEvent<HTMLButtonElement>) {
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return;
    const distance = event.clientX - swipe.current.start;
    if (Math.abs(distance) < 36) return;
    swipe.current.moved = true;
    flip(distance < 0 ? 1 : -1);
  }
  function navigate(event: KeyboardEvent) {
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      event.preventDefault();
      flip(event.key === 'ArrowLeft' ? -1 : 1);
    }
  }
  return (
    <section className="hero wrap" aria-labelledby="name">
      <div className="intro">
        <h1 id="name" lang="en">Oddward<span className="station-wave" ref={wave} aria-hidden="true">
          {levels.map((height,i) => <i key={i} style={{height: height+'%'}}/>)}
        </span></h1>
        <AnimatedGroup>
        <p className="tagline">为《异环》打造的开源启动器</p>
        <p className="lead">切换账号、启动签到、回看抽卡记录。<br />预下载时提前重建文件，开服少等一会儿。</p>
        <div className="actions">
          <Download />
          <button id="tour" onClick={onTour}><svg aria-hidden="true"><use href="#play"/></svg>播放演示</button>
        </div>
        <div className="meta"><a href={release}>v{version} 正式版</a><i></i><span>国服非官方项目</span><i></i><a href="#linux">Linux 版 <svg aria-hidden="true"><use href="#next"/></svg></a></div>
        </AnimatedGroup>
      </div>
      <div className="collection" role="group" aria-label="历代版本封面" onKeyDown={navigate}>
        <button className="album" aria-label="切换唱片封面" onPointerDown={swipeStart} onPointerUp={swipeEnd}
          onPointerEnter={event => { if (event.pointerType === 'mouse') tune(1); }}
          onClick={event => { if (!swipe.current.moved || event.detail === 0) flip(1); }}>
          <span className="vinyl" aria-hidden="true" ref={disc}>
            <span className="dial" ref={dial}/>
            <canvas width="1000" height="1000" ref={vinyl}/>
            <span className="label" ref={label}><img src={symbol} alt=""/><i/><span>{current.version}</span></span>
          </span>
          <span className="spark" aria-hidden="true" />
          <span className="sleeve" ref={sleeve}>
            {covers.map(cover => <img key={cover.version} src={cover.src} className={cover === current ? 'cover current' : 'cover'}
              data-version={cover.version} alt={cover.alt} aria-hidden={cover !== current} fetchPriority={cover === current ? 'high' : 'low'}/>)}
            <span className="obi" aria-hidden="true"><img src={symbol} alt="" /><span>海特洛电台</span><b>Oddward</b><i></i></span>
          </span>
        </button>
        <div className="flips">
          <button aria-label="上一张封面" onClick={() => flip(-1)}><svg aria-hidden="true"><use href="#next"/></svg></button>
          <span aria-live="polite"><span id="edition">v{current.version} 封面</span><i/><a href={'https://www.pixiv.net/users/' + current.pixiv} target="_blank" rel="noopener">@{current.artist}</a></span>
          <button aria-label="下一张封面" onClick={() => flip(1)}><svg aria-hidden="true"><use href="#next"/></svg></button>
        </div>
      </div>
    </section>
  );
}

function Reveal({ children, className, ...props }: Pick<HTMLAttributes<HTMLDivElement>, 'children' | 'className' | 'aria-hidden'>) {
  const [entered,setEntered] = useState(false);
  return <motion.div {...props} className={(className || '') + (entered ? ' entered' : '')}
    viewport={{once:true, amount:.24}} onViewportEnter={() => setEntered(true)}>{children}</motion.div>;
}

export const Details = memo(function Details() {
  return <>
    <section className="wrap" id="more" aria-label="更多功能">
      <div className="extras">
        <article>
          <Reveal className="art language" aria-hidden="true"><span>中文</span><span>日本語</span><span>English</span><span>한국어</span></Reveal>
          <h3><a href={guide('voice')}>只换配音，保留字幕<svg aria-hidden="true"><use href="#arrow"/></svg></a></h3>
          <p>中文、日语、英语、韩语配音按需下载。退出游戏和官启后就能切换，界面与字幕语言沿用原设置。</p>
        </article>
        <article>
          <Reveal className="art archive" aria-hidden="true"><img src={covers[2].src} loading="lazy" alt="" /><img src={covers[1].src} loading="lazy" alt="" /><img src={covers[0].src} loading="lazy" alt="" /></Reveal>
          <h3><a href={guide('gallery')}>在海特洛留一本相册<svg aria-hidden="true"><use href="#arrow"/></svg></a></h3>
          <p>把新拍的照片和录像自动归档，按日期翻看，或在无限画廊里漫游。喜欢的照片还能设成启动器背景。</p>
        </article>
        <article>
          <Reveal className="art reminder" aria-hidden="true"><div><svg viewBox="0 0 24 24"><path d="M4 17h16l-2-4V9a6 6 0 0 0-12 0v4zM10 20q2 2 4 0M12 2v1"/></svg><span>本性像素</span><b>90%</b></div></Reveal>
          <h3><a href={guide('radio/reminder')}>体力快满时提醒你<svg aria-hidden="true"><use href="#arrow"/></svg></a></h3>
          <p>关联塔吉多后，为每个账号选择 80%、90% 或 100%。同步时从阈值以下升至设定值或更高，就能在通知中心看到提醒。</p>
        </article>
      </div>
    </section>

    <Benchmark />

    <section className="wrap" id="faq" aria-labelledby="faq-heading">
      <div>
        <h2 id="faq-heading">常见问题</h2>
        <a href="https://github.com/nerv-base/Oddward/issues">反馈问题 <svg aria-hidden="true"><use href="#external"/></svg></a>
      </div>
      <Accordion>
        <Question title="支持哪些平台和服务器？">
          <p>Oddward 面向《异环》国服官方渠道，支持 Windows 10 / 11 x64 和 Linux x86_64。Linux 版启动游戏需要本机已有的 Proton。</p>
        </Question>
        <Question title="已经用官方启动器装了游戏，还要重下吗？">
          <p>在 Oddward 主页点「定位游戏」，选择现有安装目录即可。更新时会校验并复用匹配的文件。请先退出游戏和官方启动器，再开始更新。</p>
        </Question>
        <Question title="可以直接用 Oddward 安装《异环》吗？">
          <p>可以。在 Windows 10 / 11 x64 上运行安装包，打开 Oddward，点击「下载游戏」，选择高清或极致画质包和一个空目录，确认下载即可。此版本面向《异环》国服官方渠道。</p>
        </Question>
        <Question title="游戏账号和密码会保存在哪里？">
          <p>勾选「在此设备保存账号」后，Windows 使用 DPAPI 和 AES-256-GCM 加密本地登录凭据。Linux 可用系统密钥环或 Bitwarden 保护本地密钥。登录密码和短信验证码仅在内存中使用。</p>
        </Question>
        <Question title="必须关联塔吉多才能启动游戏吗？">
          <p>启动、更新游戏和统计时长都可以独立使用。签到、同步抽卡记录和查看游戏数据需要关联塔吉多。关联会让手机上的塔吉多退出登录，解除关联后本地抽卡档案仍会保留。</p>
        </Question>
        <Question title="如何提前准备新版本？">
          <p>国服开放预下载后，从主页开始。在「下载与网络 → 暂存目录」开启「提前准备游戏文件」。游戏关闭且空间充足时会提前重建，启动游戏即停止。这个选项默认关闭，开启会增加磁盘读写和临时空间占用。</p>
          <p>预下载中途退出，已校验的文件会保留。开服后点击「更新游戏」，启动器会重新核对清单，复用匹配的文件和补丁，补齐差异。</p>
        </Question>
        <Question title="会发送使用统计吗？">
          <p>问候页的匿名统计默认勾选，确认保存后才会发送。你可以在「启动器设置 → 关于 → 使用统计」中随时关闭。问题报告需要手动提交，发送前可预览和关闭附件。</p>
        </Question>
      </Accordion>
    </section>
  </>;
});
