import type { KeyboardEvent, MouseEvent } from 'react';
import { useInsertionEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react';
import { createRoot } from 'react-dom/client';
import { MotionConfig } from 'motion/react';
import { symbol } from './assets';
import nitsa from './nitsa-radio.png' with { type:'file' };
import { docsHost, guide, home, packages, release } from './links';
import { Hero, Details } from './Home';
import { Showcase, type ShowcaseHandle } from './Showcase';
import { Guide, GuideBar, pageFor, type GuidePage } from './Guide';

const themeKey = 'oddward-appearance';
const homeTitle = document.title;

function initialTheme() {
  try { return localStorage.getItem(themeKey) !== 'light'; }
  catch { return true; }
}

function Theme() {
  const [dark, setDark] = useState(initialTheme);
  useLayoutEffect(() => { document.documentElement.classList.toggle('dark', dark); }, [dark]);
  function change() {
    setDark(!dark);
    try { localStorage.setItem(themeKey, dark ? 'light' : 'dark'); }
    catch { /* 禁用存储时在当前页面保留偏好。 */ }
  }
  return (
      <button className="theme" aria-label="切换深色模式" aria-pressed={dark} onClick={change}>
        <svg className="moon" viewBox="0 0 24 24" aria-hidden="true"><path d="M20.8 14A9 9 0 0 1 10 3.2 9 9 0 1 0 20.8 14Z"/></svg>
        <svg className="sun" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5"/></svg>
      </button>
  );
}

function Symbols() {
  return (
    <svg className="symbols" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
      <symbol id="external" viewBox="0 0 24 24"><path d="M5 19 19 5M6 5h13v13"/></symbol>
      <symbol id="windows" viewBox="0 0 24 24">
        <path fill="currentColor" stroke="none" d="M1 1h10v10H1zm12 0h10v10H13zM1 13h10v10H1zm12 0h10v10H13z"/>
      </symbol>
      <symbol id="next" viewBox="0 0 24 24"><path d="M9 5l7 7-7 7"/></symbol>
      <symbol id="play" viewBox="0 0 24 24">
        <circle cx="12" cy="12" r="10"/><path fill="currentColor" stroke="none" d="M10 7.8q-.7-.4-.7.5v7.4q0 .9.7.5l6.2-3.8q.7-.4 0-.8z"/>
      </symbol>
      <symbol id="arrow" viewBox="0 0 24 24"><path d="M3 12h18m-7-7 7 7-7 7"/></symbol>
      <symbol id="download" viewBox="0 0 24 24"><path d="M12 3v12m-5-5 5 5 5-5M4 16v3a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-3"/></symbol>
    </svg>
  );
}

function Header({ page }: { page: GuidePage | null }) {
  const [open, setOpen] = useState(false);
  const toggle = useRef<HTMLButtonElement>(null);
  const navigation = useRef<HTMLElement>(null);
  function closeMenu() { setOpen(false); }
  function onKeyDown(event: KeyboardEvent) {
    if (open && event.key === 'Escape') {
      closeMenu();
      toggle.current?.focus();
    }
  }
  useLayoutEffect(() => {
    if (!open) return;
    navigation.current?.querySelector('a')?.focus();
    const outside = (event: FocusEvent | PointerEvent) => {
      if (!(event.target instanceof Node)) return;
      if (!toggle.current?.contains(event.target) && !navigation.current?.contains(event.target)) closeMenu();
    };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('focusin', outside);
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('focusin', outside);
    };
  }, [open]);
  return (
  <header onKeyDown={onKeyDown} className="wrap">
    <a className="brand" href={home}><img width="34" height="34" src={symbol} alt="" />Oddward</a>
    {page ? <GuideBar page={page} /> : (
    <nav ref={navigation} className={open ? 'open' : ''} onClick={closeMenu} id="navigation" aria-label="主导航">
      <a href="#features">功能预览</a>
      <a href={guide('start')}>使用文档</a>
      <a href="#bench">性能实测</a>
      <a href="#faq">常见问题</a>
      <a href={release}>更新日志 <svg aria-hidden="true"><use href="#external"/></svg></a>
    </nav>
    )}
    <div className="tools">
      <Theme />
      <a className="github" aria-label="GitHub 仓库" href="https://github.com/nerv-base/Oddward" target="_blank" rel="noopener">
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path fill="currentColor" stroke="none" d="M12 .5A11.7 11.7 0 0 0 8.3 23.3c.6.1.8-.3.8-.6v-2.2c-3.3.7-4-1.4-4-1.4-.5-1.4-1.3-1.7-1.3-1.7-1-.8.1-.8.1-.8 1.2.1 1.8 1.3 1.8 1.3 1.1 1.8 2.8 1.3 3.5 1a2.5 2.5 0 0 1 .7-1.6c-2.7-.3-5.4-1.3-5.4-5.8 0-1.3.4-2.4 1.2-3.2-.1-.3-.5-1.5.2-3.2 0 0 1-.3 3.3 1.2a11.8 11.8 0 0 1 6 0c2.2-1.5 3.2-1.2 3.2-1.2.7 1.7.3 2.9.1 3.2.8.8 1.3 1.9 1.3 3.2 0 4.5-2.8 5.5-5.4 5.8.4.4.8 1.1.8 2.2v3.2c0 .3.2.7.8.6A11.7 11.7 0 0 0 12 .5Z"/>
      </svg>
      <span>GitHub</span>
    </a>
      {!page && (
    <button className="menu" aria-label="导航菜单" ref={toggle} aria-expanded={open} onClick={() => setOpen(!open)} aria-controls="navigation">
      <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M3 7h18M3 17h18"/></svg>
    </button>
      )}
    </div>
  </header>
  );
}

function Footer() {
  return <footer id="linux" className="wrap" onClickCapture={rememberLanding}>
    <div className="signoff">
      <div className="airwaves" aria-hidden="true"/>
      <div className="signoff-copy">
        <div className="station-name"><span className="station-wave" aria-hidden="true">
          {[30,60,90,54,100,70,38].map((height,i) => <i key={i} style={{height:height+'%'}}/>)}
        </span>海特洛电台</div>
        <h2>海特洛见，鉴定师！</h2>
        <p>下载 Oddward 1.0 后，<span>选择「定位游戏」即可复用已有安装。</span></p>
        <div className="choices">
          <a className="primary" href={packages.setup}><svg aria-hidden="true"><use href="#windows"/></svg>Windows x64</a>
          <a className="secondary" href={packages.appImage}><svg aria-hidden="true"><use href="#download"/></svg>Linux AppImage</a>
          <a href={release}>更多格式 <svg aria-hidden="true"><use href="#external"/></svg></a>
        </div>
      </div>
      <img className="mascot" width="1254" height="1254" src={nitsa} loading="lazy" decoding="async" alt="妮夏抱着黑胶唱片，挥手道别"/>
    </div>
    <div className="credits">
      <div className="attribution">
        <a className="brand" href="#home"><img src={symbol} width="30" height="30" alt=""/>Oddward</a>
        <span>玩家开发的《异环》非官方启动器</span>
      </div>
      <div className="resources">
        <a href={guide('start')}>使用文档</a>
        <a href={guide('build')}>开发者文档</a>
        <a href="https://github.com/nerv-base/Oddward/blob/main/LICENSE">GPL-3.0-or-later</a>
        <a href="https://github.com/nerv-base/Oddward/releases/latest">获取最新版 <svg aria-hidden="true"><use href="#external"/></svg></a>
      </div>
      <a className="to-top" aria-label="回到顶部" href="#home"><svg aria-hidden="true"><use href="#arrow"/></svg></a>
    </div>
  </footer>;
}

function subscribe(callback: () => void) {
  window.addEventListener('hashchange', callback);
  return () => window.removeEventListener('hashchange', callback);
}

function rememberLanding(event: MouseEvent) {
  if (!(event.target instanceof Element)) return;
  if (!event.target.closest('a[href^="#docs/"]') || event.ctrlKey || event.metaKey || event.shiftKey) return;
  history.replaceState({ ...history.state, landingScroll:window.scrollY }, '');
}

function App() {
  const hash = useSyncExternalStore(subscribe, () => location.hash);
  const page = pageFor(hash) || (docsHost ? pageFor('#docs/start') : null);
  const player = useRef<ShowcaseHandle>(null);
  const previous = useRef<boolean | null>(null);
  useInsertionEffect(() => {
    document.documentElement.classList.toggle('reading', Boolean(page));
  }, [page]);
  useLayoutEffect(() => {
    document.title = page ? page.title + ' · Oddward 文档' : homeTitle;
    // 返回教程入口时，首页刚从隐藏状态恢复，由页面还原原来的阅读位置。
    if (!page && previous.current && Number.isFinite(history.state?.landingScroll)) {
      window.scrollTo({ top:history.state.landingScroll, behavior:'instant' });
    } else if (!page && previous.current !== false && hash) {
      document.getElementById(hash.slice(1))?.scrollIntoView({ behavior: 'instant' });
    }
    previous.current = Boolean(page);
  }, [page, hash]);
  return (
    <MotionConfig reducedMotion="user">
      <Symbols />
      <Header page={page} />
      {!docsHost && <main id="landing" onClickCapture={rememberLanding} hidden={Boolean(page)}>
        <Hero onTour={() => player.current?.start()} />
        <Showcase ref={player} />
        <Details />
      </main>}
      {!page && <Footer />}
      <Guide page={page} hash={hash} />
    </MotionConfig>
  );
}

// 兼容旧的单站文档链接和书签。
if (location.hostname === 'oddward.org' && location.hash.startsWith('#docs/')) {
  location.replace(guide(location.hash.slice('#docs/'.length)));
}

const container = document.getElementById('app');
if (!container) throw new Error('缺少站点挂载节点 #app');
const root = import.meta.hot ? (import.meta.hot.data.root ??= createRoot(container)) : createRoot(container);
root.render(<App />);
