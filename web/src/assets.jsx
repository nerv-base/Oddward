import Radio from 'kubai-icons-react/line/icons/radio';
import UserGroup from 'kubai-icons-react/line/icons/user-group';
import Download from 'kubai-icons-react/line/icons/download';
import CalendarCheck from 'kubai-icons-react/line/icons/calendar-check';
import ChartLine from 'kubai-icons-react/line/icons/chart-line';
import UserStar from 'kubai-icons-react/line/icons/user-star';
import Clock from 'kubai-icons-react/line/icons/clock';
import { asset } from './links.js';
import brand from '../../internal/branding/symbol.svg' with { type: 'file' };
import cover0 from '../../docs/screenshots/oddward-v1.0.0-cover.png' with { type: 'file' };
import cover1 from '../../docs/screenshots/oddward-v0.5.1-cover.png' with { type: 'file' };
import cover2 from '../../docs/screenshots/oddward-v0.5.0-cover.png' with { type: 'file' };
import station from '../../artifacts/website/screens/station.png' with { type: 'file' };
import accounts from '../../artifacts/website/screens/accounts.png' with { type: 'file' };
import preload from '../../artifacts/website/screens/preload.png' with { type: 'file' };
import checkin from '../../artifacts/website/screens/checkin.png' with { type: 'file' };
import trend from '../../artifacts/website/screens/trend.png' with { type: 'file' };
import record from '../../artifacts/website/screens/record.png' with { type: 'file' };
import playtime from '../../artifacts/website/screens/playtime.png' with { type: 'file' };

export const symbol = asset(brand);
export const setup = 'https://github.com/nerv-base/Oddward/releases/download/v1.0.0/oddward-1.0.0-setup.exe';
export const appImage = 'https://github.com/nerv-base/Oddward/releases/download/v1.0.0/Oddward-1.0.0-x86_64.AppImage';
export const covers = [
  { src: cover0, version: '1.0.0', artist: '25℃', pixiv: '102284126', alt: 'Oddward 1.0.0 封面插画，作者 25℃' },
  { src: cover1, version: '0.5.1', artist: '微桑', pixiv: '11714216', alt: 'Oddward 0.5.1 封面插画，作者 微桑' },
  { src: cover2, version: '0.5.0', artist: 'Doge', pixiv: '20234873', alt: 'Oddward 0.5.0 封面插画，作者 Doge' },
];

export const scenes = [
  {
    id: 'radio', title: '海特洛电台', short: '首页',
    description: '收藏喜欢的角色封面，每天轮换。打开便签，看看本性像素几点回满。',
    src: asset(station), focus: [1030, 600], alt: '海特洛电台首页与启动游戏入口',
    icon: <Radio aria-hidden="true"/>,
  },
  {
    id: 'accounts', title: '多账号切换', short: '切号',
    description: '在本机保存最多 16 个账号。启动前从首页选好账号，下次登录时直接使用。',
    src: asset(accounts), focus: [1100, 490], alt: '首页展开已保存账号列表',
    icon: <UserGroup aria-hidden="true"/>,
  },
  {
    id: 'preload', title: '预下载与提前重建', short: '预下载',
    description: '趁游戏关闭时提前重建文件。开服后核对正式清单，复用匹配的文件，只补齐差异。',
    src: asset(preload), focus: [1060, 460], alt: '预下载中的剩余时间、进度与速率曲线',
    icon: <Download aria-hidden="true"/>,
  },
  {
    id: 'checkin', title: '启动签到', short: '签到',
    description: '游戏签到和塔吉多社区签到可独立开启。点「启动游戏」时，每项每天最多尝试一次。',
    src: asset(checkin), focus: [958, 370], alt: '每日签到页的游戏和社区签到开关',
    icon: <CalendarCheck aria-hidden="true"/>,
  },
  {
    id: 'wish', title: '抽卡分析', short: '抽卡',
    description: '手动更新近半年的 S 级记录，按角色和卡池回看每次出货用了多少抽。',
    src: asset(trend), focus: [265, 355], alt: '限定卡池的出 S 记录与抽数趋势',
    icon: <ChartLine aria-hidden="true"/>,
  },
  {
    id: 'data', title: '角色档案', short: '角色',
    description: '按属性筛选角色，查看空幕评分与装备词条，用方向键逐个对比配装。',
    src: asset(record), focus: [1070, 325], alt: '角色战斗属性、空幕评分和装备详情',
    icon: <UserStar aria-hidden="true"/>,
  },
  {
    id: 'time', title: '游玩时长', short: '时长',
    description: '从月历到年度热力图，回看通过 Oddward 启动的游戏时长。支持导出 CSV 和 JSON。',
    src: asset(playtime), focus: [275, 340], alt: '游玩时长、近七天趋势与年度热力图',
    icon: <Clock aria-hidden="true"/>,
  },
];
