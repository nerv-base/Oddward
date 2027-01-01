import { type ReactNode, Children, useSyncExternalStore } from 'react';
import { motion, type Variants } from 'motion/react';

const reduced = window.matchMedia('(prefers-reduced-motion: reduce)');
function subscribe(onChange: () => void) {
  reduced.addEventListener('change', onChange);
  return () => reduced.removeEventListener('change', onChange);
}
export function useReduced() {
  return useSyncExternalStore(subscribe, () => reduced.matches);
}

// 改自 Motion Primitives 的 AnimatedGroup，只保留首屏使用的滑入预设。
const container = { visible: { transition: { staggerChildren:.075, delayChildren:.11 } } };
const item: Variants = {
  hidden: { opacity:0, y:20 },
  visible: { opacity:1, y:0, transition:{ duration:.52, ease:[.22,1,.36,1] } },
};
export function AnimatedGroup({ children }: { children: ReactNode }) {
  const skip = useReduced();
  return <motion.div initial={skip ? false : 'hidden'} animate="visible" variants={container}>
    {Children.map(children, child => <motion.div variants={item}>{child}</motion.div>)}
  </motion.div>;
}
