import type { KeyboardEvent as ReactKeyboardEvent, Ref } from 'react';
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { motion } from 'motion/react';
import * as Dialog from '@radix-ui/react-dialog';
import Search from 'kubai-icons-react/line/icons/search';
import Menu from 'kubai-icons-react/line/icons/menu';
import Copy from 'kubai-icons-react/line/icons/copy';
import Check from 'kubai-icons-react/line/icons/check';
import hljs from 'highlight.js/lib/core';
import go from 'highlight.js/lib/languages/go';
import powershell from 'highlight.js/lib/languages/powershell';
import bash from 'highlight.js/lib/languages/bash';
import { home, version } from './links';
import { groups } from './articles';
import { developerSections } from './development';
import { scenes } from './assets';
import { useReduced } from './movement';

hljs.registerLanguage('go', go);
hljs.registerLanguage('powershell', powershell);
hljs.registerLanguage('bash', bash);

const pages = groups.flatMap(group => group.pages.map(page => ({ ...page, group: group.name })));

export type GuidePage = (typeof pages)[number];

const sidebar = groups.flatMap(group => group.sections || [group]);

export function pageFor(hash: string) {
  const [area, id] = hash.split('/');
  if (area !== '#docs') return null;
  return pages.find(page => page.id === id) || pages[0];
}

// 搜索仅使用本地文章，输入内容不拼入 HTML。
const searchIndex = pages.flatMap(page => {
  const path = '#docs/' + page.id;
  const items = [{ title: page.title, context: page.group, body: page.intro, path }];
  for (const [id, title, html] of page.sections) {
    const node = document.createElement('div');
    node.innerHTML = html;
    items.push({ title, context: page.title, body: node.textContent, path: path + '/' + id });
  }
  return items;
});

function score(item: (typeof searchIndex)[number], keyword: string) {
  const title = item.title.toLowerCase();
  if (title === keyword) return 5;
  if (title.startsWith(keyword)) return 4;
  if (title.includes(keyword)) return 3;
  return item.body.toLowerCase().includes(keyword) ? 2 : 0;
}

function findResults(text: string) {
  const keyword = text.trim().toLowerCase();
  if (!keyword) return searchIndex.filter(item =>
    ['#docs/start', '#docs/preload/rebuild', '#docs/voice', '#docs/accounts/link'].includes(item.path));
  return searchIndex.map(item => ({ item, rank: score(item, keyword) }))
    .filter(result => result.rank > 0)
    .sort((a, b) => b.rank - a.rank)
    .map(result => result.item);
}

function SearchBox({ input, close }: { input: Ref<HTMLInputElement>; close: () => void }) {
  const navigating = useRef(false);
  const [query, setQuery] = useState('');
  const [selected, setSelected] = useState(0);
  const matches = useMemo(() => findResults(query), [query]);
  const current = matches.length ? 'match-' + selected : undefined;
  useLayoutEffect(() => {
    if (!current) return;
    const row = document.getElementById(current);
    if (!row?.parentElement) return;
    // 仅移动结果列表，避免弹窗挂载时把下面的文章也滚动到页尾。
    const list = row.parentElement;
    const box = list.getBoundingClientRect();
    const bounds = row.getBoundingClientRect();
    if (selected === 0) list.scrollTop = 0;
    else if (bounds.top < box.top) list.scrollTop += bounds.top - box.top;
    else if (bounds.bottom > box.bottom) list.scrollTop += bounds.bottom - box.bottom;
  }, [current, query, selected]);

  function onKeyDown(event: ReactKeyboardEvent<HTMLInputElement>) {
    if (event.nativeEvent.isComposing || !current) return;
    if (event.key === 'Enter') {
      event.preventDefault();
      document.getElementById(current)?.click();
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const offset = event.key === 'ArrowDown' ? 1 : -1;
      setSelected((selected + offset + matches.length) % matches.length);
    }
  }
  return <Dialog.Portal>
    <Dialog.Overlay className="modal-backdrop search-backdrop" />
    <Dialog.Content id="search-dialog" aria-describedby={undefined}
      onCloseAutoFocus={event => { if (navigating.current) event.preventDefault(); }}
      onEscapeKeyDown={event => { if (event.isComposing) event.preventDefault(); }}>
      <Dialog.Title className="sr-only">搜索文档</Dialog.Title>
      <div className="query">
        <input type="search" ref={input} aria-controls="results" aria-label="搜索文档" aria-activedescendant={current}
          autoComplete="off" placeholder="搜索文档，例如「语音包」" value={query} onKeyDown={onKeyDown}
          onChange={event => { setQuery(event.target.value); setSelected(0); }} />
        <Dialog.Close aria-label="关闭搜索">Esc</Dialog.Close>
      </div>
      <div id="results" role="listbox" aria-label="搜索结果" aria-live="polite">
        {!matches.length && <p>没有找到匹配的内容，试试「预下载」或「账号」。</p>}
        {matches.map((item,i) => <a key={item.path} id={'match-'+i} role="option" href={item.path} tabIndex={-1}
          aria-selected={i === selected} onClick={event => {
            if (event.metaKey || event.ctrlKey || event.shiftKey) return;
            navigating.current = true;
            close();
          }}>
          <span>{item.title}</span><small>{item.context}</small>
        </a>)}
      </div>
    </Dialog.Content>
  </Dialog.Portal>;
}

export function GuideBar({ page }: { page: GuidePage }) {
  const [open, setOpen] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    function openSearch(event: KeyboardEvent) {
      if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'k') return;
      event.preventDefault();
      if (input.current) input.current.select();
      else setOpen(true);
    }
    const close = () => setOpen(false);
    document.addEventListener('keydown', openSearch);
    window.addEventListener('hashchange', close);
    return () => {
      document.removeEventListener('keydown', openSearch);
      window.removeEventListener('hashchange', close);
    };
  }, []);
  return <>
    <Dialog.Root open={open} onOpenChange={setOpen}>
      <Dialog.Trigger id="guide-search" className="doc-only" aria-label="搜索文档">
        <Search aria-hidden="true"/><span>搜索文档</span><kbd>{/Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ K' : 'Ctrl K'}</kbd>
      </Dialog.Trigger>
      {open && <SearchBox input={input} close={() => setOpen(false)}/>}
    </Dialog.Root>
    <div className="doc-only guide-links">
      {groups.map(group => <a key={group.name} href={'#docs/'+group.pages[0].id}
        aria-current={page.group === group.name || undefined}>
        {group.name}{page.group === group.name && <motion.i layoutId="section-tab"/>}
      </a>)}
    </div>
  </>;
}

function Commands({ language, text }: { language: string; text: string }) {
  const code = useRef<HTMLElement>(null);
  const timer = useRef<number | undefined>(undefined);
  const label = language === 'Go' ? '复制代码' : '复制命令';
  const [message, setMessage] = useState(label);
  const highlighted = useMemo(() => hljs.highlight(text, {language:language.toLowerCase()}).value, [language, text]);
  useEffect(() => () => clearTimeout(timer.current), []);
  async function copy() {
    try {
      await navigator.clipboard.writeText(text);
      setMessage('已复制');
    } catch {
      if (!code.current) return;
      const selection = window.getSelection();
      if (!selection) return;
      selection.selectAllChildren(code.current);
      setMessage('已选中，请手动复制');
    }
    clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setMessage(label), 2000);
  }
  return <>
    <div className="code-bar">{language}
      <button type="button" onClick={copy} aria-live="polite">
        <motion.span key={message} initial={{ scale: .7 }} animate={{ scale: 1 }} aria-hidden="true">
          {message === '已复制' ? <Check/> : <Copy/>}
        </motion.span>
        {message}
      </button>
    </div>
    <pre data-language={language}><code ref={code} dangerouslySetInnerHTML={{__html:highlighted}}/></pre>
  </>;
}

// 只解析仓库内的静态文章。把预格式化代码独立出来交给复制按钮。
function SectionBody({ html }: { html: string }) {
  return useMemo(() => html.split(/(<pre[^>]*>[\s\S]*?<\/pre>)/).map((part,i) => {
    if (!part) return null;
    if (!part.startsWith('<pre')) return <div key={i} dangerouslySetInnerHTML={{__html:part}}/>;
    const pre = new DOMParser().parseFromString(part, 'text/html').querySelector('pre');
    if (!pre) return null;
    return <Commands key={i} language={pre.dataset.language || 'PowerShell'} text={pre.textContent}/>;
  }), [html]);
}

function Reader({ page, direction }: { page: GuidePage; direction: number }) {
  const index = pages.indexOf(page);
  const image = scenes.find(scene => scene.id === page.id);
  const reduced = useReduced();
  return <motion.article className="reader" initial={reduced ? false : { transform:'translateX('+direction*32+'px)', opacity:.18 }}
    animate={{transform:'none', opacity:1}} transition={{duration:reduced ? 0 : .38, ease:[.22,1,.36,1]}}>
    <div className="breadcrumb"><a href={home}>Oddward {version}</a><svg aria-hidden="true"><use href="#next"/></svg>{page.group}</div>
    <h1 tabIndex={-1}>{page.title}</h1>
    <div className="article-content">
      <p className="summary">{page.intro}</p>
      {page.sections.map(([id,title,html],i) => {
        const anchor = 'docs/'+page.id+'/'+id;
        return <section key={id}>
          <h2 id={anchor} tabIndex={-1}><a href={'#'+anchor}>{title}</a></h2>
          <SectionBody html={html}/>
          {i === 0 && image && <figure><img width="1280" height="720" src={image.src} alt={image.alt}/>
            <figcaption>{image.alt} · 示例数据</figcaption></figure>}
        </section>;
      })}
    </div>
    <div className="paging">
      {index > 0 && <a rel="prev" href={'#docs/'+pages[index-1].id}><small>上一页</small>{pages[index-1].title}</a>}
      {index+1 < pages.length && <a rel="next" href={'#docs/'+pages[index+1].id}><small>下一页</small>{pages[index+1].title}</a>}
    </div>
  </motion.article>;
}

function Outline({ page, hash }: { page: GuidePage; hash: string }) {
  const [active, setActive] = useState(0);
  useLayoutEffect(() => {
    const headings = Array.from(document.querySelectorAll('.article-content h2'));
    function markSection() {
      let index = headings.findLastIndex(h => h.getBoundingClientRect().top <= 145);
      // 页尾留白不够时，仍然高亮刚跳转的章节。
      if (window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 1) {
        const anchor = headings.findIndex(h => '#' + h.id === hash && h.getBoundingClientRect().top >= 100);
        index = anchor >= 0 ? anchor : headings.length - 1;
      }
      setActive(Math.max(0, index));
    }
    const frame = requestAnimationFrame(markSection);
    window.addEventListener('scroll', markSection, {passive:true});
    window.addEventListener('resize', markSection);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener('scroll', markSection);
      window.removeEventListener('resize', markSection);
    };
  }, [page, hash]);
  return <aside id="outline" aria-label="页内目录">
    <h2>本页目录</h2>
    {page.sections.map(([id,title],i) => <a key={id} href={'#docs/'+page.id+'/'+id}
      aria-current={i === active ? 'location' : undefined}>{title}</a>)}
  </aside>;
}

// 切换到靠下的章节时，让同组的后续文章也出现在可见范围。
function revealSection(menu: HTMLElement) {
  const active = menu.querySelector<HTMLElement>('[aria-current]');
  if (!active || !menu.clientHeight) return;
  const section = active.closest('section');
  const target = section && section.offsetHeight < menu.clientHeight ? section : active;
  if (target.offsetTop < menu.scrollTop || target.offsetTop + target.offsetHeight > menu.scrollTop + menu.clientHeight) {
    menu.scrollTop = Math.max(0, target.offsetTop - 28);
  }
}

export function Guide({ page, hash }: { page: GuidePage | null; hash: string }) {
  const [open, setOpen] = useState(false);
  const previous = useRef(-1);
  const menu = useRef<HTMLElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const index = page ? pages.indexOf(page) : -1;
  const direction = index < previous.current ? -1 : 1;
  useLayoutEffect(() => {
    previous.current = index;
    setOpen(false);
    if (!page) return;
    function locate() {
      const section = document.getElementById(hash.slice(1));
      if (section) section.scrollIntoView({behavior:'instant'});
      else window.scrollTo({top:0, behavior:'instant'});
      (section || document.querySelector<HTMLElement>('.reader h1'))?.focus({preventScroll:true});
    }
    function repeat(event: MouseEvent) {
      if (!hash || event.defaultPrevented || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
      const link = event.target instanceof Element && event.target.closest('a');
      // 仅重复点击本页当前锚点时手动定位，保留下载、跨站和新窗口导航。
      if (!link || link.href !== location.href || link.target || link.hasAttribute('download')) return;
      event.preventDefault();
      locate();
    }
    locate();
    document.addEventListener('click',repeat);
    return () => document.removeEventListener('click',repeat);
  }, [page, hash, index]);
  useLayoutEffect(() => {
    if (page && menu.current) revealSection(menu.current);
    if (!open) return;
    function close(event: MouseEvent) {
      if (event.target instanceof Node && !button.current?.contains(event.target)) setOpen(false);
    }
    function key(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        setOpen(false);
        button.current?.focus();
      }
      if (event.ctrlKey || event.metaKey) setOpen(false);
    }
    document.addEventListener('click',close);
    document.addEventListener('keydown',key);
    return () => {
      document.removeEventListener('click',close);
      document.removeEventListener('keydown',key);
    };
  },[page,open]);
  return <main id="guide" hidden={!page}>
    <div className="guide-mobile">
      <button id="open-guide-menu" ref={button} aria-expanded={open} aria-controls="guide-menu" onClick={() => setOpen(!open)}>
        <Menu aria-hidden="true"/>文档目录
      </button>
      <a href={home}>返回首页</a>
    </div>
    <div className="guide-grid">
      <aside id="guide-menu" ref={menu} className={open ? 'open' : ''} aria-label="文档导航">
        {sidebar.map(group => <section key={group.name} className={developerSections.includes(group) ? 'developer-section' : undefined}>
          <h2>{group.name}</h2>
          {group.pages.map(item => <a key={item.id} href={'#docs/'+item.id} aria-current={item.id === page?.id ? 'page' : undefined}>
            {item.id === page?.id && <motion.i layoutId="guide-mark" transition={{type:'spring', stiffness:480, damping:36}}/>}{item.title}
          </a>)}
        </section>)}
      </aside>
      {page && <Reader key={page.id} page={page} direction={direction}/>}
      {page && <Outline page={page} hash={hash}/>}
    </div>
  </main>;
}
