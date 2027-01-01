import type { KeyboardEvent, PointerEvent, Ref } from 'react';
import { useEffect, useImperativeHandle, useLayoutEffect, useRef, useState } from 'react';
import * as Dialog from '@radix-ui/react-dialog';
import * as ToggleGroup from '@radix-ui/react-toggle-group';
import { type MotionValue, animate, motion, useMotionValue, useMotionValueEvent, useTransform } from 'motion/react';
import { guide } from './links';
import { scenes } from './assets';

const step = 5;
const duration = scenes.length * step;
const indexAt = (seconds: number) => Math.min(scenes.length - 1, Math.floor(seconds / step));
const clock = (seconds: number) => '00:' + String(Math.floor(seconds)).padStart(2, '0');

interface ChapterProps {
  index: number;
  jump: (index: number) => void;
}

function Viewer({ index, jump }: ChapterProps) {
  const [zoom, setZoom] = useState(false);
  const viewport = useRef<HTMLDivElement>(null);
  const scene = scenes[index];
  useLayoutEffect(() => {
    const el = viewport.current;
    if (zoom && el) el.scrollTo(scene.focus[0] - el.clientWidth / 2, scene.focus[1] - el.clientHeight / 2);
  }, [scene, zoom]);
  function move(event: KeyboardEvent) {
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      event.preventDefault();
      jump(index + (event.key === 'ArrowLeft' ? -1 : 1));
    }
  }
  return <Dialog.Portal>
    <Dialog.Overlay className="modal-backdrop" />
    <Dialog.Content className="shot-dialog" aria-describedby={undefined} onKeyDown={move}>
      <Dialog.Title className="sr-only">查看原生截图</Dialog.Title>
      <div ref={viewport} className={zoom ? 'viewer zoomed' : 'viewer'}>
        <img src={scene.src} width="1280" height="720" alt={scene.alt}/>
      </div>
      <div className="viewer-controls">
        <button id="prev-shot" aria-label="上一张" onClick={() => jump(index-1)}><svg aria-hidden="true"><use href="#arrow"/></svg></button>
        <span aria-live="polite">{scene.short} · {index + 1} / {scenes.length}</span>
        <button id="next-shot" aria-label="下一张" onClick={() => jump(index+1)}><svg aria-hidden="true"><use href="#arrow"/></svg></button>
        <button id="zoom" aria-pressed={zoom} onClick={() => setZoom(!zoom)}>原始尺寸</button>
        <Dialog.Close id="close-shot" aria-label="关闭大图"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 5l14 14M5 19 19 5"/></svg></Dialog.Close>
      </div>
    </Dialog.Content>
  </Dialog.Portal>;
}

function Chapters({ index, jump }: ChapterProps) {
  return <ToggleGroup.Root type="single" className="chapters" aria-label="选择功能" value={String(index)}
    onValueChange={value => jump(value === '' ? index : Number(value))}>
    {scenes.map((scene,i) => <div key={scene.id} className="chapter">
      <ToggleGroup.Item value={String(i)} aria-label={scene.title} data-name={scene.short} aria-controls={'info-'+scene.id}>
        {scene.icon}<span>{scene.title}</span><small>{scene.short}</small>
      </ToggleGroup.Item>
      <div className="chapter-body" id={'info-'+scene.id} inert={index !== i}>
        <div><h3>{scene.title}</h3><p>{scene.description}</p>
          <a href={guide(scene.id)}>查看教程 <svg aria-hidden="true"><use href="#arrow"/></svg></a>
        </div>
      </div>
    </div>)}
  </ToggleGroup.Root>;
}

interface TimelineProps {
  position: MotionValue<number>;
  playing: boolean;
  seek: (seconds: number) => void;
  setScrubbing: (dragging: boolean) => void;
}

// 每帧只改进度条的 transform。时间读数按十分之一秒取整，跨章节才切换图片。
function Timeline({ position, playing, seek, setScrubbing }: TimelineProps) {
  const [value, setValue] = useState(0);
  const [preview, setPreview] = useState<number | null>(null);
  const scaleX = useTransform(position, [0, duration], [0, 1]);
  useMotionValueEvent(position, 'change', seconds => setValue(Math.floor(seconds * 10) / 10));
  function point(event: PointerEvent<HTMLInputElement>) {
    if (playing || event.currentTarget.hasPointerCapture(event.pointerId)) return;
    const ratio = event.nativeEvent.offsetX / event.currentTarget.clientWidth;
    setPreview(Math.min(duration, Math.max(0, Math.round(duration * ratio * 10) / 10)));
  }
  function key(event: KeyboardEvent<HTMLInputElement>) {
    const directions: Record<string, number> = { ArrowRight: 1, ArrowUp: 1, ArrowLeft: -1, ArrowDown: -1 };
    setPreview(null);
    if (event.key === 'End' || event.key === 'Home') {
      event.preventDefault();
      seek(event.key === 'End' ? duration : 0);
    } else if (directions[event.key]) {
      event.preventDefault();
      seek(Math.min(duration, Math.max(0, (indexAt(value) + directions[event.key]) * step)));
    }
  }
  return <>
    <div className={'scrubber' + (preview != null && !playing ? ' previewing' : '')}>
      <div className="timeline" aria-hidden="true"><motion.i style={{scaleX}} /></div>
      {preview != null && <span className="seek-hint" aria-hidden="true" style={{ '--cursor': `${preview / duration * 100}%` }}>
        <b>{scenes[indexAt(preview)].short}</b><time>{clock(preview)}</time>
      </span>}
      <input id="seek" type="range" min="0" max={duration} step="0.1" aria-label="演示进度" value={value}
        aria-valuetext={scenes[indexAt(value)].short + ' · ' + clock(value)} onKeyDown={key}
        onPointerMove={point} onPointerLeave={() => setPreview(null)}
        onPointerDown={event => {
          if (event.button !== 0) return;
          seek(position.get());
          setScrubbing(true);
          event.currentTarget.setPointerCapture(event.pointerId);
        }}
        onLostPointerCapture={() => { setScrubbing(false); setPreview(null); }}
        onChange={event => {
          const next = event.currentTarget.valueAsNumber;
          seek(next);
          setPreview(next);
        }} />
    </div>
    <span className="counter" aria-hidden="true"><b>{clock(value)}</b><span> / </span><time>{clock(duration)}</time></span>
  </>;
}

export interface ShowcaseHandle {
  start(): void;
}

export function Showcase({ ref }: { ref: Ref<ShowcaseHandle> }) {
  const section = useRef<HTMLElement>(null);
  const play = useRef<HTMLButtonElement>(null);
  const position = useMotionValue(0);
  const [playing, setPlaying] = useState(false);
  const [open, setOpen] = useState(false);
  const [scrubbing, setScrubbing] = useState(false);
  const [entered, setEntered] = useState(false);
  const [frame, setFrame] = useState({index:0, previous:0});
  const {index, previous} = frame;
  const current = useRef(0);
  useMotionValueEvent(position, 'change', seconds => {
    const next = indexAt(seconds);
    if (current.current === next) return;
    setFrame({index:next, previous:current.current});
    current.current = next;
  });
  function pause() {
    position.stop();
    setPlaying(false);
  }
  function seek(seconds: number) {
    pause();
    position.set(seconds);
  }
  function jump(next: number) {
    seek(((next + scenes.length) % scenes.length) * step);
  }
  function resume() {
    if (position.get() >= duration) position.set(0);
    setPlaying(true);
    animate(position, duration, {duration:duration - position.get(), ease:'linear', onComplete:() => setPlaying(false)});
  }
  useImperativeHandle(ref, () => ({start(){
    position.set(0);
    play.current?.focus({preventScroll:true});
    section.current?.scrollIntoView({block:'start'});
    resume();
  }}));
  useEffect(() => {
    const hide = () => { if(document.hidden) pause(); };
    document.addEventListener('visibilitychange', hide);
    return () => {
      document.removeEventListener('visibilitychange', hide);
      position.stop();
    };
  }, [position]);
  return <section id="features" ref={section} className={'wrap'+(playing?' playing':'')+(scrubbing?' scrubbing':'')}
    style={{'--direction': index > previous ? 1 : -1}} aria-label="Oddward 原生界面截图">
    <motion.div className={'player'+(entered?' entered':'')} viewport={{once:true, amount:.24}} onViewportEnter={() => setEntered(true)}>
      <Chapters index={index} jump={jump}/>
      <div className="shell">
        <Dialog.Root open={open} onOpenChange={value => { pause(); setOpen(value); }}>
          <Dialog.Trigger asChild>
            <motion.button className={index < 3 && previous < 3 ? 'shots same-page' : 'shots'} aria-label="放大查看当前截图" onViewportLeave={pause}>
              {scenes.map((scene,i) => <img key={scene.id} className={i === index ? 'active' : ''} src={scene.src}
                aria-hidden={index !== i} fetchPriority={i === 0 ? 'high':'low'} width="1280" height="720" alt={scene.alt}/>)}
              <span className="expand"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 10V4h6m4 0h6v6m0 4v6h-6m-4 0H4v-6"/></svg>放大查看</span>
            </motion.button>
          </Dialog.Trigger>
          {open && <Viewer index={index} jump={jump}/>}
        </Dialog.Root>
        <div className="transport">
          <button id="back" aria-label="上一个演示" onClick={() => jump(index-1)}><svg aria-hidden="true"><use href="#arrow"/></svg></button>
          <button id="playback" ref={play} aria-label={playing?'暂停演示':'播放演示'} onClick={playing?pause:resume}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path className="play" d="M7 4L20 12 7 20Z"/><path className="pause" d="M7 5h3v14H7ZM14 5h3v14h-3Z"/></svg>
          </button>
          <button id="forward" aria-label="下一个演示" onClick={() => jump(index+1)}><svg aria-hidden="true"><use href="#arrow"/></svg></button>
          <Timeline position={position} playing={playing} seek={seek} setScrubbing={setScrubbing}/>
        </div>
      </div>
    </motion.div>
    <p className="source">Oddward 1.0 原生界面 · 示例数据</p>
  </section>;
}
