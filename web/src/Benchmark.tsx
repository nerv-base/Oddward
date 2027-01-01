import { useState } from 'react';
import { motion } from 'motion/react';
import NumberFlow from '@number-flow/react';
import { LineSparkline } from '@bklit/ui';
import { useReduced } from './movement';

// 每列按 Oddward、官方启动器排列。图表、读数和明细表使用同一份实测数据。
type Pair = [oddward: number, official: number];
const rounds: [startup: Pair, memory: Pair, cpu: Pair][] = [
  [[0.208, 2.720], [118.4, 327.7], [0.03, 0.47]],
  [[0.216, 2.430], [123.1, 316.4], [0.04, 0.62]],
  [[0.170, 2.444], [129.9, 343.3], [0.06, 0.55]],
  [[0.215, 2.427], [120.8, 338.8], [0.04, 0.59]],
  [[0.199, 2.439], [117.6, 342.9], [0.10, 0.65]],
];
const metrics = [
  {title:'进程冷启动', unit:'窗口可见 · 秒', digits:3},
  {title:'首页内存', unit:'私有工作集 · MiB', digits:1},
  {title:'首页 CPU', unit:'整机占用率', digits:2, suffix:'%'},
].map((metric,column) => ({
  ...metric,
  products: ['Oddward','官方启动器'].map((name,product) => {
    const data = rounds.map(row => row[column][product]);
    return { name, data, median:data.toSorted((a,b) => a-b)[2] };
  }),
}));
const numeric = (value: number) => value;

function Metric({ metric, round }: { metric: (typeof metrics)[number]; round: number | null }) {
  const {title,unit,digits,suffix = '',products} = metric;
  const [entered,setEntered] = useState(false);
  const reduced = useReduced();
  const values = products.map(product => round === null ? product.median : product.data[round]);
  const format = {minimumFractionDigits:digits, maximumFractionDigits:digits};
  return <motion.figure className={entered ? 'entered' : ''} viewport={{once:true, amount:.24}} onViewportEnter={() => setEntered(true)}>
    <figcaption>{title} <span>{unit}</span></figcaption>
    {products.map(({name,data},i) => <div className="measure" key={name}>
      <div>
        {name}
        <LineSparkline data={data} dataKey={numeric} width={68} height={24} curve="linear" strokeWidth={1.65}
          color={i === 0 ? 'var(--accent)' : 'var(--muted-foreground)'} interactive={false} hoverIndex={round}
          hoverTransition={!reduced} animate={!reduced} crosshair={false} showHighlight={false}
          aria-label={name + '五轮' + title + '，' + data.join('，')}/>
        <b>
          <span className="sr-only">{values[i].toFixed(digits)+suffix}</span>
          <span aria-hidden="true"><NumberFlow value={values[i]} locales="en-US" format={format} animated={!reduced} suffix={suffix}/></span>
        </b>
      </div>
      <div className="bar" style={{ '--length': `${values[i] / Math.max(...values) * 100}%` }}/>
    </div>)}
  </motion.figure>;
}

export function Benchmark() {
  const [round, setRound] = useState<number | null>(null);
  return (
    <section className="wrap" id="bench" aria-labelledby="bench-title">
      <div className="bench-intro">
        <h2 id="bench-title">启动速度与资源占用</h2>
        <p>同一台 Windows 电脑上，按五轮中位数计算，Oddward 主窗口早出现 2.23 秒，首页少占约 218 MiB 内存。</p>
      </div>
      <div className="rounds" role="group" aria-label="选择实测轮次">
        {[null, ...rounds.keys()].map(i => <button key={i ?? 'median'} onClick={() => setRound(i)} aria-pressed={i === round}>
          {i === round && <motion.i layoutId="round" transition={{type:'spring', stiffness:420, damping:35}}/>}
          {i === null ? '中位数' : '第 '+(i+1)+' 轮'}
        </button>)}
      </div>
      <div className="metrics" aria-live="polite">
        {metrics.map(metric => <Metric key={metric.title} metric={metric} round={round}/>)}
      </div>
      <p className="bench-note">1.0 发布前的开发版 <a href="https://github.com/nerv-base/Oddward/commit/a8c684a6b59367130bf837cb64a13b981ac87f18">main · a8c684a</a> 与国服官方启动器 1.0.7.1216 各测 5 轮，默认显示中位数。小折线展示各自的五轮变化，横条按同一指标比较，越短越好。</p>
      <details>
        <summary>测试环境与逐轮数据</summary>
        <p>2026 年 12 月 27 日，Windows 11、Core Ultra 9 275HX、24 个逻辑处理器。两款启动器都以普通用户权限运行，窗口为 1280 × 720。启动测试每轮交换先后顺序，各项独立取中位数。</p>
        <p>首页测试时未登录、未关联游戏目录。预热后每次退出整组进程，保留应用缓存和 Windows 文件缓存。从运行启动器入口计时到主窗口首次可见，此时内容可能仍在加载。</p>
        <p>窗口出现 10 秒后，连续 15 秒采样启动器及其子进程。内存取每秒私有工作集总和的平均值。CPU 占用按整组进程累计 CPU 时间除以采样时长和逻辑处理器数计算。</p>
        <table>
          <caption>启动与首页占用 · 每格按 Oddward / 官启排列</caption>
          <thead><tr><th scope="col">轮次</th><th scope="col">启动（秒）</th><th scope="col">内存（MiB）</th><th scope="col">CPU（%）</th></tr></thead>
          <tbody>{rounds.map((round,i) => <tr key={i}>
            <th scope="row">{i+1}</th>
            {round.map((pair,j) => <td key={j}>{pair.map(value => value.toFixed(metrics[j].digits)).join(' / ')}</td>)}
          </tr>)}</tbody>
        </table>
      </details>
    </section>
  );
}
