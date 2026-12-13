import React, { useState } from 'react';
import {
  ArrowRight,
  ArrowUpRight,
  Award,
  BarChart3,
  Building2,
  Check,
  CheckCircle2,
  Coins,
  ExternalLink,
  FileCheck2,
  FileSpreadsheet,
  Layers,
  Lock,
  Moon,
  PackageCheck,
  Printer,
  ScanLine,
  ShieldCheck,
  Sparkles,
  Stamp,
  Sun,
  TrendingUp,
  Truck,
  X,
} from 'lucide-react';
import { Button, IconButton } from '@tokeny/ui';
import {
  TokenyAppSwitcher,
  TokenyLandingFooter,
  TokenyLogoMark,
} from '../components/TokenyHeader';
import { DEFAULT_RECHARGE_URL, TOKENY_APPS } from '../tokeny';

interface LandingPageProps {
  onNavigate: (path: string) => void;
  rechargeUrl?: string;
  ssoError?: string | null;
  onDismissSsoError?: () => void;
  theme?: 'light' | 'dark';
  onToggleTheme?: () => void;
}

type HeroSceneId = 'delivery' | 'crosstab' | 'invoice' | 'waybill';

interface HeroSceneTab {
  id: HeroSceneId;
  label: string;
  badge: string;
  paper: string;
  templateId: string;
  aiPrompt: string;
  aiReply: string;
}

const HERO_SCENES: readonly HeroSceneTab[] = [
  {
    id: 'delivery',
    label: '销售送货单套打',
    badge: '固定行补空行 · 电子签章',
    paper: '针式三联 241×140mm',
    templateId: 'tpl_builtin_delivery',
    aiPrompt: '每页固定 6 行明细，不足自动补带框空行，并在右下角加盖销售专用章',
    aiReply: '已配置固定 6 行补齐规则、跨页小计与人民币大写汇总，并定位透明电子印章。',
  },
  {
    id: 'crosstab',
    label: '集团经营交叉表',
    badge: '双向动态展开 · 同比预警',
    paper: 'A4 横向 297×210mm',
    templateId: 'tpl_builtin_crosstab',
    aiPrompt: '按大区与城市分组纵向合并，横向按季度展开营收并高亮低于目标的区域',
    aiReply: '已生成大区×季度交叉汇总结构，自动计算全国占比并对异常项启用红绿预警标色。',
  },
  {
    id: 'invoice',
    label: '财务票据精准校准',
    badge: '底图叠印校准 · 自动缩字',
    paper: '标准票据联 240×140mm',
    templateId: 'tpl_builtin_vat_invoice',
    aiPrompt: '导入扫描票据底图对齐购销方栏位，超长企业名称自动缩字不换行',
    aiReply: '已完成票据栏位对齐与进纸偏移补偿，纳税人识别号与金额栏已锁定防溢出格式。',
  },
  {
    id: 'waybill',
    label: '仓储物流电子面单',
    badge: '一维条码 · 隐私脱敏',
    paper: '热敏标签 100×150mm',
    templateId: 'tpl_builtin_waybill',
    aiPrompt: '生成三段路由大字码、运单条形码与签收二维码，收件人手机号自动脱敏',
    aiReply: '已排版标准 100×150mm 热敏面单，内置条码校验与收寄件人电话星号保护。',
  },
];

interface SolutionTab {
  id: string;
  team: string;
  icon: React.FC<{ size?: number; className?: string }>;
  headline: string;
  pain: string;
  outcomes: string[];
  deliverables: string[];
  templateId: string;
  ctaLabel: string;
}

const SOLUTIONS: readonly SolutionTab[] = [
  {
    id: 'supply',
    team: '供应链与生产仓储',
    icon: PackageCheck,
    headline: '从采购入库到三联送货单，百张业务单据一键合单连打',
    pain: '告别手工在 Excel 里反复调行高、算分页、对针孔，彻底解决跨页断行与末页空行错位。',
    outcomes: [
      '明细行数固定自动补齐带边框空行，适配各类多联针式套打纸与激光单据',
      '直接上传业务导出的 Excel / CSV 清单，数秒合并输出百页连续无水印 PDF',
      '支持物料一维条码、批次追踪二维码与质检合格电子印章精准叠印',
    ],
    deliverables: ['三联采购送货单', '生产领料与入库单', '托盘物料批次唛头', '设备巡检合格证'],
    templateId: 'tpl_builtin_delivery',
    ctaLabel: '体验供应链出单模板',
  },
  {
    id: 'finance',
    team: '企业财务与税务核算',
    icon: TrendingUp,
    headline: '严谨的中国式财务报表规范，自动核算本页小计与人民币大写',
    pain: '无需编写繁琐宏脚本，轻松应对斜线多级表头、母子公司合并对账与财务凭证归档。',
    outcomes: [
      '原生内置人民币大写转换、跨页本页小计、累计汇总与借贷平衡自动校验',
      '支持双向交叉动态展开与同环比红绿条件预警，经营异常一目了然',
      '像素级对齐纸质增值税票据、银行支票与标准记账凭证，支持微调打印机进纸偏移',
    ],
    deliverables: ['标准财务记账凭证', '大区季度交叉经营表', '往来账款对账函', '增值税票据套打联'],
    templateId: 'tpl_builtin_voucher',
    ctaLabel: '打开财务核算样板',
  },
  {
    id: 'logistics',
    team: '电商零售与物流履约',
    icon: Truck,
    headline: '高吞吐热敏面单与商品价签批量出单，客户隐私默认合规脱敏',
    pain: '多渠道订单格式不一？上传订单表格即可自动匹配收寄件信息并批量生成标准热敏面单。',
    outcomes: [
      '内置 100×150mm、100×100mm、40×30mm 等主流热敏面单与零售价签规格',
      '支持大字三段路由码、运单条形码与售后追踪二维码高清晰度矢量生成',
      '内置手机号、身份证号自动脱敏格式，保障终端消费者隐私合规',
    ],
    deliverables: ['WMS 物流电子面单', '跨境仓储箱唛标签', '门店零售商品价签', '大促拣货波次单'],
    templateId: 'tpl_builtin_waybill',
    ctaLabel: '体验物流面单套打',
  },
  {
    id: 'public',
    team: '医疗检验与政企文书',
    icon: Building2,
    headline: '纸质历史表单拍照即还原，快速完成标准化电子归档与批量制证',
    pain: '面对样式复杂的传统检验报告、公文函件与资质证书，无需从零画线排版。',
    outcomes: [
      '上传纸质单据扫描件或照片，AI 助手自动识别表头、单元格结构与套打栏位',
      '检验指标偏高 ↑ / 偏低 ↓ 自动标色提示，支持双栏并排明细紧凑排版',
      '输出高精度矢量 PDF 存档件，放大任意倍数线条文字依然锐利清晰',
    ],
    deliverables: ['临床检验报告单', '企业荣誉与培训证书', '人事薪资保密条', '标准购销合同附件'],
    templateId: 'tpl_builtin_hospital_lab',
    ctaLabel: '查看医疗与政企样板',
  },
];

const SHOWCASE_TEMPLATES = [
  {
    id: 'tpl_builtin_delivery',
    name: '三联采购送货单',
    category: '供应链仓储',
    kind: 'delivery' as const,
    paper: '241 × 140 mm',
    highlight: '固定 6 行补空 · 电子红章',
    desc: '自动补齐末页带框空行，内置跨页小计、合计人民币大写与单据流水条码。',
  },
  {
    id: 'tpl_builtin_crosstab',
    name: '大区 × 季度交叉经营表',
    category: '财务经营分析',
    kind: 'crosstab' as const,
    paper: 'A4 横向',
    highlight: '双向展开 · 红绿预警',
    desc: '纵向大区城市合并分组、横向季度动态展开，含斜线表头、全国占比与达成率标色。',
  },
  {
    id: 'tpl_builtin_vat_invoice',
    name: '增值税票据精准套打',
    category: '税务票据',
    kind: 'invoice' as const,
    paper: '240 × 140 mm',
    highlight: '底图校准 · 超长缩字',
    desc: '精准对齐实体票据栏位，支持超长企业名称自动缩字、税率核算与进纸偏移补偿。',
  },
  {
    id: 'tpl_builtin_voucher',
    name: '标准财务记账凭证',
    category: '会计核算',
    kind: 'voucher' as const,
    paper: '210 × 120 mm',
    highlight: '借贷平衡 · 大写金额',
    desc: '标准 5 行会计科目分录排版，自动校验借贷方金额平衡并转换人民币大写。',
  },
  {
    id: 'tpl_builtin_waybill',
    name: 'WMS 物流热敏电子面单',
    category: '物流与电商',
    kind: 'waybill' as const,
    paper: '100 × 150 mm',
    highlight: '三段路由码 · 号码脱敏',
    desc: '含高对比三段路由大字码、运单条形码、签收追踪二维码与收寄件电话隐私脱敏。',
  },
  {
    id: 'tpl_builtin_hospital_lab',
    name: '临床医学检验报告单',
    category: '医疗与政企',
    kind: 'medical' as const,
    paper: 'A5 横向',
    highlight: '双栏排版 · 异常箭头',
    desc: '标准检验科报告样式，支持样本条码与测定结果偏高 ↑ / 偏低 ↓ 自动标色。',
  },
];

/** Realistic miniature document thumbnail for template showroom cards */
const TemplateVisualThumb: React.FC<{ kind: (typeof SHOWCASE_TEMPLATES)[number]['kind'] }> = ({
  kind,
}) => {
  if (kind === 'delivery' || kind === 'voucher') {
    return (
      <div className="ig-paper-sheet relative w-full h-full rounded-lg bg-white border border-slate-200/90 p-3 shadow-2xs flex flex-col justify-between overflow-hidden">
        <div className="flex items-center justify-between border-b border-slate-200 pb-1.5">
          <div>
            <div className="text-[10px] font-bold text-slate-800">
              {kind === 'delivery' ? '星辰装备 · 销售送货单' : '记 账 凭 证（银付 0042）'}
            </div>
            <div className="text-[8px] text-slate-400">2026-12-11 · 核算单位：华东事业部</div>
          </div>
          <div className="flex items-center gap-[1.5px] h-4 px-1 bg-slate-50 rounded">
            {[2, 1, 3, 1, 2, 1, 2, 3, 1].map((w, idx) => (
              <span
                key={idx}
                style={{ width: w }}
                className="h-3 bg-slate-700 inline-block"
              />
            ))}
          </div>
        </div>
        <div className="my-1.5 border border-slate-300 text-[8px]">
          <div className="grid grid-cols-4 bg-slate-100 font-semibold text-slate-700 border-b border-slate-300 px-1.5 py-0.5">
            <span className="col-span-2">{kind === 'delivery' ? '物料品名' : '会计科目'}</span>
            <span className="text-right">{kind === 'delivery' ? '数量' : '借方'}</span>
            <span className="text-right">{kind === 'delivery' ? '金额' : '贷方'}</span>
          </div>
          <div className="grid grid-cols-4 px-1.5 py-0.5 border-b border-slate-200 text-slate-600">
            <span className="col-span-2 truncate">
              {kind === 'delivery' ? '伺服电机组 750W' : '库存商品—智能终端'}
            </span>
            <span className="text-right font-mono">{kind === 'delivery' ? '12' : '48,600'}</span>
            <span className="text-right font-mono">{kind === 'delivery' ? '29,760' : '—'}</span>
          </div>
          <div className="grid grid-cols-4 px-1.5 py-0.5 border-b border-slate-200 text-slate-600">
            <span className="col-span-2 truncate">
              {kind === 'delivery' ? '精密行星减速机' : '银行存款—基本户'}
            </span>
            <span className="text-right font-mono">{kind === 'delivery' ? '12' : '—'}</span>
            <span className="text-right font-mono">{kind === 'delivery' ? '18,840' : '48,600'}</span>
          </div>
          <div className="grid grid-cols-4 px-1.5 py-0.5 bg-indigo-50/60 font-semibold text-slate-800">
            <span className="col-span-3">合计：肆万捌仟陆佰元整</span>
            <span className="text-right font-mono text-indigo-700">¥48,600</span>
          </div>
        </div>
        {kind === 'delivery' && (
          <div className="absolute right-4 bottom-2.5 w-11 h-11 rounded-full border-2 border-rose-500/75 text-rose-500/80 flex items-center justify-center rotate-[-14deg] text-[7px] font-bold tracking-tight bg-rose-50/20">
            销售专用章
          </div>
        )}
      </div>
    );
  }

  if (kind === 'crosstab') {
    return (
      <div className="ig-paper-sheet w-full h-full rounded-lg bg-white border border-slate-200/90 p-3 shadow-2xs flex flex-col justify-between">
        <div className="flex items-center justify-between">
          <span className="text-[10px] font-bold text-slate-800">2026 大区 × 季度营收达成总表</span>
          <span className="text-[8px] px-1.5 py-0.5 rounded bg-emerald-50 text-emerald-700 font-semibold">
            同比 +18.4%
          </span>
        </div>
        <div className="border border-slate-200 rounded overflow-hidden text-[8px]">
          <div className="grid grid-cols-5 bg-slate-100 font-semibold text-slate-700 px-1.5 py-1 border-b border-slate-200">
            <span>大区 \ 季度</span>
            <span className="text-right">Q1</span>
            <span className="text-right">Q2</span>
            <span className="text-right">Q3</span>
            <span className="text-right">达成率</span>
          </div>
          {[
            { r: '华东大区', q1: '1,280', q2: '1,540', q3: '1,890', p: '112%', ok: true },
            { r: '华南大区', q1: '960', q2: '1,120', q3: '1,350', p: '104%', ok: true },
            { r: '华北大区', q1: '840', q2: '790', q3: '810', p: '89%', ok: false },
          ].map((row) => (
            <div
              key={row.r}
              className="grid grid-cols-5 px-1.5 py-0.5 border-b last:border-b-0 border-slate-100 text-slate-600"
            >
              <span className="font-semibold text-slate-800">{row.r}</span>
              <span className="text-right font-mono">{row.q1}</span>
              <span className="text-right font-mono">{row.q2}</span>
              <span className="text-right font-mono">{row.q3}</span>
              <span
                className={`text-right font-mono font-bold ${
                  row.ok ? 'text-emerald-600' : 'text-rose-600'
                }`}
              >
                {row.p}
              </span>
            </div>
          ))}
        </div>
        <div className="flex items-end gap-1.5 h-5 px-1">
          {[55, 72, 92, 64, 85, 48, 78, 96].map((h, i) => (
            <div
              key={i}
              style={{ height: `${h}%` }}
              className="flex-1 rounded-t-xs bg-indigo-500/75"
            />
          ))}
        </div>
      </div>
    );
  }

  if (kind === 'invoice') {
    return (
      <div className="w-full h-full rounded-lg bg-[#fffdf9] border border-amber-300/80 p-3 shadow-2xs flex flex-col justify-between">
        <div className="flex items-center justify-between border-b border-amber-300/70 pb-1">
          <span className="text-[8px] font-mono text-amber-800">NO. 3100264180</span>
          <span className="text-[10px] font-bold text-rose-700 tracking-wide">
            增值税专用票据套打联
          </span>
          <span className="text-[8px] text-amber-700">校准 ±0.0mm</span>
        </div>
        <div className="grid grid-cols-2 gap-1.5 text-[8px] border border-amber-300/80 p-1.5 bg-white/80">
          <div>
            <div className="text-amber-800 font-semibold">购买方：华芯精密装备有限公司</div>
            <div className="font-mono text-[7.5px] text-slate-500">91320594MA1X88902K</div>
          </div>
          <div className="border-l border-amber-200 pl-1.5">
            <div className="text-amber-800 font-semibold">税率：13% · 价税合计</div>
            <div className="font-mono font-bold text-indigo-700">¥113,000.00</div>
          </div>
        </div>
        <div className="flex items-center justify-between text-[8px] text-slate-500">
          <span>大写：壹拾壹万叁仟元整</span>
          <span className="px-1.5 py-0.5 rounded bg-rose-50 text-rose-600 font-semibold">
            底图套准已锁定
          </span>
        </div>
      </div>
    );
  }

  if (kind === 'waybill') {
    return (
      <div className="ig-paper-sheet w-full h-full rounded-lg bg-white border border-slate-300 p-3 shadow-2xs flex flex-col justify-between">
        <div className="flex items-center justify-between border-b-2 border-slate-900 pb-1">
          <span className="text-xs font-black tracking-tight text-slate-900">沪 - 浦东 - 03A</span>
          <span className="text-[8px] font-bold px-1.5 py-0.5 bg-slate-900 text-white rounded-xs">
            标准次日达
          </span>
        </div>
        <div className="flex items-center justify-between gap-2 py-1 border-b border-slate-200">
          <div className="text-[8px] space-y-0.5 min-w-0">
            <div className="font-bold text-slate-800 truncate">收：张*明 138****5620</div>
            <div className="text-slate-500 truncate">上海市浦东新区张江高科园区 88 号</div>
          </div>
          <div className="w-8 h-8 shrink-0 border border-slate-800 p-0.5 grid grid-cols-3 gap-0.5">
            {Array.from({ length: 9 }).map((_, i) => (
              <span
                key={i}
                className={i % 2 === 0 ? 'bg-slate-900' : 'bg-slate-200'}
              />
            ))}
          </div>
        </div>
        <div className="flex items-center justify-center gap-[2px] h-3.5">
          {[3, 1, 2, 1, 3, 2, 1, 2, 3, 1, 2, 1, 3, 1, 2].map((w, i) => (
            <span key={i} style={{ width: w }} className="h-full bg-slate-900 inline-block" />
          ))}
        </div>
      </div>
    );
  }

  return (
    <div className="ig-paper-sheet w-full h-full rounded-lg bg-white border border-slate-200/90 p-3 shadow-2xs flex flex-col justify-between">
      <div className="flex items-center justify-between border-b border-slate-200 pb-1">
        <span className="text-[10px] font-bold text-slate-800">临床检验中心 · 生化检验报告</span>
        <span className="text-[8px] font-mono text-slate-400">样本 #26121109</span>
      </div>
      <div className="text-[8px] divide-y divide-slate-100 border border-slate-200 rounded">
        <div className="grid grid-cols-4 bg-slate-50 px-1.5 py-0.5 font-semibold text-slate-600">
          <span className="col-span-2">检验项目</span>
          <span className="text-right">结果</span>
          <span className="text-right">提示</span>
        </div>
        <div className="grid grid-cols-4 px-1.5 py-0.5 text-slate-700">
          <span className="col-span-2">空腹血糖 (GLU)</span>
          <span className="text-right font-mono">5.12</span>
          <span className="text-right text-emerald-600">正常</span>
        </div>
        <div className="grid grid-cols-4 px-1.5 py-0.5 text-slate-700 bg-rose-50/40">
          <span className="col-span-2">总胆固醇 (TC)</span>
          <span className="text-right font-mono font-bold text-rose-600">6.48</span>
          <span className="text-right font-bold text-rose-600">↑ 偏高</span>
        </div>
      </div>
      <div className="flex justify-between text-[7.5px] text-slate-400">
        <span>审核医师：林知远</span>
        <span>矢量高清归档</span>
      </div>
    </div>
  );
};

/** Interactive document stage inside the Hero right column */
const HeroInteractiveSheet: React.FC<{ sceneId: HeroSceneId }> = ({ sceneId }) => {
  if (sceneId === 'crosstab') {
    const rows = [
      { region: '华东大区', city: '上海 / 苏州', q1: '4,280,000', q2: '4,960,000', q3: '5,820,000', rate: '116.4%', up: true },
      { region: '华东大区', city: '杭州 / 宁波', q1: '2,910,000', q2: '3,340,000', q3: '3,790,000', rate: '108.2%', up: true },
      { region: '华南大区', city: '深圳 / 广州', q1: '3,650,000', q2: '3,920,000', q3: '4,410,000', rate: '105.0%', up: true },
      { region: '华北大区', city: '北京 / 天津', q1: '2,480,000', q2: '2,310,000', q3: '2,190,000', rate: '88.3%', up: false },
    ];
    return (
      <div className="ig-paper-sheet rounded-xl border border-slate-200 bg-white p-4 shadow-xs">
        <div className="flex items-center justify-between pb-3 border-b border-slate-100">
          <div>
            <div className="text-sm font-bold text-slate-900">
              星辰集团 2026 年度大区 × 季度经营业绩交叉汇总表
            </div>
            <div className="text-[11px] text-slate-500 mt-0.5">
              编制部门：集团财务管理中心 · 币种：人民币（元）
            </div>
          </div>
          <span className="px-2.5 py-1 rounded-full bg-emerald-50 border border-emerald-200/80 text-[11px] font-semibold text-emerald-700">
            集团整体达成 107.8%
          </span>
        </div>
        <div className="mt-3 overflow-x-auto">
          <table className="w-full border-collapse text-[11px]">
            <thead>
              <tr className="bg-slate-100/90 text-slate-700">
                <th className="border border-slate-300 px-2.5 py-1.5 text-left">经营大区</th>
                <th className="border border-slate-300 px-2.5 py-1.5 text-left">核心城市群</th>
                <th className="border border-slate-300 px-2.5 py-1.5 text-right">Q1 营收</th>
                <th className="border border-slate-300 px-2.5 py-1.5 text-right">Q2 营收</th>
                <th className="border border-slate-300 px-2.5 py-1.5 text-right">Q3 营收</th>
                <th className="border border-slate-300 px-2.5 py-1.5 text-right">目标达成</th>
              </tr>
            </thead>
            <tbody className="text-slate-700">
              {rows.map((r) => (
                <tr key={r.city} className="hover:bg-indigo-50/30">
                  <td className="border border-slate-200 px-2.5 py-1.5 font-semibold text-slate-900">
                    {r.region}
                  </td>
                  <td className="border border-slate-200 px-2.5 py-1.5">{r.city}</td>
                  <td className="border border-slate-200 px-2.5 py-1.5 text-right font-mono">{r.q1}</td>
                  <td className="border border-slate-200 px-2.5 py-1.5 text-right font-mono">{r.q2}</td>
                  <td className="border border-slate-200 px-2.5 py-1.5 text-right font-mono font-semibold">
                    {r.q3}
                  </td>
                  <td className="border border-slate-200 px-2.5 py-1.5 text-right font-mono">
                    <span
                      className={`inline-flex px-1.5 py-0.5 rounded font-bold ${
                        r.up ? 'bg-emerald-50 text-emerald-700' : 'bg-rose-50 text-rose-700'
                      }`}
                    >
                      {r.rate}
                    </span>
                  </td>
                </tr>
              ))}
              <tr className="bg-slate-50 font-bold text-slate-900">
                <td colSpan={2} className="border border-slate-300 px-2.5 py-1.5">
                  全国合计（自动汇总）
                </td>
                <td className="border border-slate-300 px-2.5 py-1.5 text-right font-mono">13,320,000</td>
                <td className="border border-slate-300 px-2.5 py-1.5 text-right font-mono">14,530,000</td>
                <td className="border border-slate-300 px-2.5 py-1.5 text-right font-mono text-indigo-700">
                  16,210,000
                </td>
                <td className="border border-slate-300 px-2.5 py-1.5 text-right font-mono text-emerald-700">
                  107.8%
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    );
  }

  if (sceneId === 'invoice') {
    return (
      <div className="ig-paper-sheet rounded-xl border border-amber-300/90 bg-[#fffdf8] p-4 shadow-xs">
        <div className="flex items-center justify-between border-b border-amber-300/70 pb-2.5">
          <span className="text-[11px] font-mono text-amber-900">发票代码：031002600111</span>
          <div className="text-center">
            <div className="text-sm font-bold text-rose-700 tracking-wider">
              增值税专用票据 · 套打定位画布
            </div>
            <div className="h-0.5 bg-rose-600/60 mt-0.5 rounded-full" />
          </div>
          <span className="px-2 py-0.5 rounded bg-emerald-50 border border-emerald-200 text-[10px] font-semibold text-emerald-700">
            扫描底图已对齐
          </span>
        </div>
        <div className="mt-3 grid grid-cols-1 sm:grid-cols-2 gap-2.5 text-[11px]">
          <div className="rounded-lg border border-amber-200 bg-white p-2.5 space-y-1">
            <div className="text-[10px] font-semibold text-amber-800">购买方信息（超长自动缩字）</div>
            <div className="font-semibold text-slate-900 truncate">
              华芯微电子智能装备（苏州工业园区）股份有限公司
            </div>
            <div className="font-mono text-[10px] text-slate-500">税号：91320594MA1X88902K</div>
          </div>
          <div className="rounded-lg border border-amber-200 bg-white p-2.5 space-y-1">
            <div className="text-[10px] font-semibold text-amber-800">打印偏移微调补偿</div>
            <div className="font-semibold text-slate-900">水平 X: +0.4 mm · 垂直 Y: -0.2 mm</div>
            <div className="text-[10px] text-emerald-700">已适配针式票据打印机免重排</div>
          </div>
        </div>
        <div className="mt-2.5 rounded-lg border border-amber-200 bg-white p-2.5 flex items-center justify-between text-xs">
          <span className="font-medium text-slate-700">
            价税合计（大写）：<strong className="text-slate-900">壹拾肆万陆仟玖佰元整</strong>
          </span>
          <span className="font-mono font-bold text-indigo-700 text-sm">¥146,900.00</span>
        </div>
      </div>
    );
  }

  if (sceneId === 'waybill') {
    return (
      <div className="ig-paper-sheet rounded-xl border border-slate-300 bg-white p-4 shadow-xs">
        <div className="flex items-center justify-between border-b-2 border-slate-900 pb-2.5">
          <div>
            <div className="text-[10px] font-semibold text-slate-500">标准热敏电子面单 · 100×150mm</div>
            <div className="text-xl font-black tracking-tight text-slate-900 mt-0.5">
              沪 - 浦东张江 - B12
            </div>
          </div>
          <div className="text-right">
            <span className="inline-block px-2.5 py-1 rounded bg-slate-900 text-white text-xs font-bold">
              尊享次日达
            </span>
            <div className="text-[10px] font-mono text-slate-500 mt-1">波次 #W20261211-08</div>
          </div>
        </div>
        <div className="mt-3 grid grid-cols-12 gap-3 items-center">
          <div className="col-span-8 space-y-2 text-xs">
            <div className="rounded-lg bg-slate-50 border border-slate-200 p-2.5">
              <div className="flex items-center justify-between">
                <span className="font-bold text-slate-900">收件人：陈*宇 139****8821</span>
                <span className="text-[10px] px-1.5 py-0.5 rounded bg-indigo-50 text-indigo-700 font-semibold">
                  隐私已保护
                </span>
              </div>
              <div className="text-[11px] text-slate-600 mt-1">
                上海市浦东新区科苑路 399 号张江创新园 6 号楼
              </div>
            </div>
            <div className="flex items-center gap-[2px] h-7 px-2 py-1 bg-white border border-slate-200 rounded">
              {[3, 1, 2, 1, 4, 1, 2, 2, 1, 3, 1, 2, 1, 3, 2, 1, 4, 1, 2, 1, 3, 2].map((w, i) => (
                <span key={i} style={{ width: w * 2 }} className="h-full bg-slate-900 inline-block" />
              ))}
              <span className="ml-auto font-mono text-[10px] text-slate-500">SF16890244182</span>
            </div>
          </div>
          <div className="col-span-4 flex flex-col items-center justify-center rounded-lg border border-slate-200 p-2.5 bg-slate-50/50">
            <div className="w-16 h-16 border-2 border-slate-900 p-1 grid grid-cols-4 gap-0.5 bg-white">
              {Array.from({ length: 16 }).map((_, i) => (
                <span
                  key={i}
                  className={i % 3 === 0 || i === 5 || i === 10 ? 'bg-slate-900' : 'bg-slate-100'}
                />
              ))}
            </div>
            <span className="mt-1.5 text-[10px] font-semibold text-slate-600">扫码签收溯源</span>
          </div>
        </div>
      </div>
    );
  }

  // Default: delivery note with stamp + padded blank row
  return (
    <div className="ig-paper-sheet relative rounded-xl border border-slate-200 bg-white p-4 shadow-xs overflow-hidden">
      <div className="flex items-center justify-between pb-2.5 border-b border-slate-100">
        <div>
          <div className="text-sm font-bold text-slate-900">
            星辰智能装备股份有限公司 · 销售送货单（客户联）
          </div>
          <div className="text-[11px] text-slate-500 mt-0.5">
            购货客户：华芯微电子装备（苏州）有限公司
          </div>
        </div>
        <div className="text-right font-mono text-[11px] text-slate-600">
          <div className="font-semibold text-slate-900">NO. SH-20261211-088</div>
          <div className="text-[10px] text-slate-400">第 1 页 / 共 1 页</div>
        </div>
      </div>

      <table className="mt-3 w-full border-collapse text-[11px]">
        <thead>
          <tr className="bg-slate-100 text-slate-700">
            <th className="border border-slate-300 px-2 py-1.5 text-center w-10">序号</th>
            <th className="border border-slate-300 px-2.5 py-1.5 text-left">物料名称与规格</th>
            <th className="border border-slate-300 px-2 py-1.5 text-center w-12">单位</th>
            <th className="border border-slate-300 px-2 py-1.5 text-right w-14">数量</th>
            <th className="border border-slate-300 px-2.5 py-1.5 text-right w-24">金额 (元)</th>
          </tr>
        </thead>
        <tbody className="text-slate-700">
          <tr>
            <td className="border border-slate-200 px-2 py-1.5 text-center font-mono">1</td>
            <td className="border border-slate-200 px-2.5 py-1.5 font-medium">
              高响应交流伺服电机组 750W
            </td>
            <td className="border border-slate-200 px-2 py-1.5 text-center">套</td>
            <td className="border border-slate-200 px-2 py-1.5 text-right font-mono">6</td>
            <td className="border border-slate-200 px-2.5 py-1.5 text-right font-mono">14,880.00</td>
          </tr>
          <tr>
            <td className="border border-slate-200 px-2 py-1.5 text-center font-mono">2</td>
            <td className="border border-slate-200 px-2.5 py-1.5 font-medium">
              精密斜齿行星减速机 1:10
            </td>
            <td className="border border-slate-200 px-2 py-1.5 text-center">台</td>
            <td className="border border-slate-200 px-2 py-1.5 text-right font-mono">6</td>
            <td className="border border-slate-200 px-2.5 py-1.5 text-right font-mono">9,120.00</td>
          </tr>
          <tr className="text-slate-400 bg-slate-50/40">
            <td className="border border-slate-200 px-2 py-1.5 text-center">—</td>
            <td className="border border-slate-200 px-2.5 py-1.5">
              （固定 6 行排版：不足行自动补齐标准边框空行）
            </td>
            <td className="border border-slate-200 px-2 py-1.5" />
            <td className="border border-slate-200 px-2 py-1.5" />
            <td className="border border-slate-200 px-2.5 py-1.5" />
          </tr>
          <tr className="bg-indigo-50/50 font-semibold text-slate-900">
            <td colSpan={4} className="border border-slate-300 px-2.5 py-1.5">
              合计人民币（大写）：贰万肆仟元整
            </td>
            <td className="border border-slate-300 px-2.5 py-1.5 text-right font-mono text-indigo-700 font-bold">
              ¥24,000.00
            </td>
          </tr>
        </tbody>
      </table>

      {/* Realistic Translucent Company Seal */}
      <div
        aria-hidden="true"
        className="pointer-events-none absolute right-7 bottom-3 w-16 h-16 rounded-full border-2 border-rose-500/75 text-rose-600/80 flex flex-col items-center justify-center rotate-[-12deg] bg-rose-50/15"
      >
        <span className="text-[7px] font-bold tracking-tight">星辰智能装备</span>
        <span className="text-[10px] leading-none my-0.5">★</span>
        <span className="text-[7.5px] font-extrabold">销售专用章</span>
      </div>
    </div>
  );
};

export const LandingPage: React.FC<LandingPageProps> = ({
  onNavigate,
  rechargeUrl,
  ssoError,
  onDismissSsoError,
  theme = 'light',
  onToggleTheme,
}) => {
  const effectiveRecharge = rechargeUrl || DEFAULT_RECHARGE_URL;
  const [activeSceneId, setActiveSceneId] = useState<HeroSceneId>('delivery');
  const [activeSolutionId, setActiveSolutionId] = useState<string>(SOLUTIONS[0].id);

  const activeScene = HERO_SCENES.find((s) => s.id === activeSceneId) ?? HERO_SCENES[0];
  const activeSolution = SOLUTIONS.find((s) => s.id === activeSolutionId) ?? SOLUTIONS[0];

  return (
    <div
      data-testid="landing-page"
      className="min-h-screen flex flex-col bg-[#f8fafc] text-slate-900 selection:bg-indigo-600 selection:text-white"
    >
      {/* 1. Locked 64px Tokeny Landing Header */}
      <header className="tk-lp-header">
        <div className="tk-lp-header-inner">
          <div className="tk-lp-brand-group">
            <TokenyAppSwitcher currentAppId="inkgrid" rechargeUrl={effectiveRecharge} />
            <span className="tk-v-sep" />
            <a
              href="/"
              onClick={(e) => {
                e.preventDefault();
                onNavigate('/');
              }}
              className="tk-lp-brand-link"
            >
              <TokenyLogoMark size={28} />
              <span className="tk-lp-brand-cn">墨格</span>
              <span className="tk-lp-brand-en">InkGrid</span>
            </a>
            <span className="tk-lp-badge">Tokeny 云服务</span>
          </div>

          <nav className="tk-lp-nav">
            <a href="#features">核心能力</a>
            <a href="#templates">行业模板</a>
            <a href="#ecosystem">生态服务</a>
          </nav>

          <div className="tk-lp-actions">
            {onToggleTheme && (
              <IconButton
                size="sm"
                variant="ghost"
                label={theme === 'dark' ? '切换浅色主题' : '切换深色主题'}
                onClick={onToggleTheme}
              >
                {theme === 'dark' ? <Sun size={16} /> : <Moon size={16} />}
              </IconButton>
            )}
            <a
              href={effectiveRecharge}
              target="_blank"
              rel="noopener noreferrer"
              className="tk-lp-btn-ghost hidden sm:inline-flex"
            >
              了解积分权益
            </a>
            <Button
              size="sm"
              variant="primary"
              onClick={() => onNavigate('/workspace')}
            >
              进入工作台
            </Button>
          </div>
        </div>
      </header>

      {ssoError && (
        <div
          role="status"
          className="bg-amber-50 border-b border-amber-200/80 px-6 py-2.5 text-xs text-amber-900 flex items-center justify-center gap-3"
        >
          <span>
            {ssoError === 'access_denied'
              ? '你已取消 Tokeny 登录授权，可随时点击「进入工作台」重新登录。'
              : 'Tokeny 登录未完成，请重新点击「进入工作台」登录。'}
          </span>
          {onDismissSsoError && (
            <button
              type="button"
              onClick={onDismissSsoError}
              aria-label="关闭提示"
              className="p-0.5 rounded hover:bg-amber-100 text-amber-700 cursor-pointer"
            >
              <X size={13} />
            </button>
          )}
        </div>
      )}

      <main className="flex-1">
        {/* 2. Commercial Split Hero & Interactive Multi-Scenario Workbench Stage */}
        <section className="relative overflow-hidden bg-gradient-to-b from-white via-white to-[#f8fafc] pt-12 pb-16 lg:pt-16 lg:pb-20 border-b border-slate-200/80">
          <div
            aria-hidden="true"
            className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_70%_50%_at_50%_-10%,rgba(99,85,255,0.12),transparent)]"
          />

          <div className="relative z-10 max-w-7xl mx-auto px-6">
            <div className="grid grid-cols-1 lg:grid-cols-12 gap-10 xl:gap-12 items-center">
              {/* Left Commercial Value Copy */}
              <div className="lg:col-span-5 flex flex-col items-start">
                <div className="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-indigo-50 border border-indigo-200/80 text-indigo-700 text-xs font-semibold mb-5">
                  <Award size={13} className="text-indigo-600" />
                  <span>Tokeny 企业级报表与智能单据云平台</span>
                </div>

                <h1 className="text-3xl sm:text-4xl xl:text-[44px] font-extrabold tracking-tight text-slate-950 leading-[1.16]">
                  让复杂中国式报表
                  <br />
                  与业务单据套打，
                  <span className="bg-gradient-to-r from-[#6355ff] via-[#4f46e5] to-indigo-500 bg-clip-text text-transparent">
                    精准高效交付
                  </span>
                </h1>

                <p className="mt-5 text-[15px] text-slate-600 leading-7">
                  专为财务、供应链、仓储与业务运营团队打造。无需部署复杂客户端，打开浏览器即可完成多级交叉财务报表、发票送货单套打与 Excel
                  百页批量合单，高清导出全程零水印。
                </p>

                <div className="mt-8 flex flex-wrap items-center gap-3">
                  <button
                    type="button"
                    onClick={() => onNavigate('/workspace')}
                    className="h-12 px-6 rounded-xl text-white text-sm font-semibold inline-flex items-center gap-2 cursor-pointer transition-all hover:opacity-95"
                    style={{
                      background: 'var(--tk-brand-gradient)',
                      boxShadow: '0 12px 28px -6px rgba(79, 70, 229, 0.42)',
                    }}
                  >
                    <span>免费进入工作台</span>
                    <ArrowRight size={16} />
                  </button>
                  <button
                    type="button"
                    onClick={() => onNavigate(`/editor/${activeScene.templateId}`)}
                    className="h-12 px-5 rounded-xl bg-white hover:bg-slate-50 text-slate-800 border border-slate-200/90 shadow-2xs text-sm font-semibold inline-flex items-center gap-2 cursor-pointer transition-colors"
                  >
                    <Printer size={15} className="text-indigo-600" />
                    <span>在线体验样板打单</span>
                  </button>
                </div>

                <div className="mt-7 grid grid-cols-2 gap-x-5 gap-y-2.5 text-xs text-slate-600">
                  <span className="inline-flex items-center gap-1.5 font-medium">
                    <CheckCircle2 size={14} className="text-emerald-500 shrink-0" />
                    PDF / Excel 原生无水印导出
                  </span>
                  <span className="inline-flex items-center gap-1.5 font-medium">
                    <CheckCircle2 size={14} className="text-emerald-500 shrink-0" />
                    39+ 财务与供应链标准模板
                  </span>
                  <span className="inline-flex items-center gap-1.5 font-medium">
                    <CheckCircle2 size={14} className="text-emerald-500 shrink-0" />
                    纸质单据拍照 AI 一键还原
                  </span>
                  <span className="inline-flex items-center gap-1.5 font-medium">
                    <CheckCircle2 size={14} className="text-emerald-500 shrink-0" />
                    企业多空间账套独立隔离
                  </span>
                </div>
              </div>

              {/* Right Interactive Multi-Scenario SaaS Product Stage */}
              <div className="lg:col-span-7">
                <div className="rounded-2xl border border-slate-200/90 bg-white shadow-[0_24px_64px_-16px_rgba(15,23,42,0.13)] overflow-hidden">
                  {/* Window Top Bar */}
                  <div className="h-10 px-4 border-b border-slate-200/80 bg-slate-50/90 flex items-center justify-between gap-2 text-xs">
                    <div className="flex items-center gap-1.5">
                      <span className="w-2.5 h-2.5 rounded-full bg-slate-300" />
                      <span className="w-2.5 h-2.5 rounded-full bg-slate-300" />
                      <span className="w-2.5 h-2.5 rounded-full bg-slate-300" />
                      <span className="ml-2 font-semibold text-slate-700 hidden sm:inline">
                        墨格商业报表工作台
                      </span>
                    </div>
                    <div className="flex items-center gap-2 text-[11px]">
                      <span className="px-2 py-0.5 rounded-md bg-white border border-slate-200 text-slate-600 font-mono">
                        {activeScene.paper}
                      </span>
                      <span className="px-2 py-0.5 rounded-md bg-indigo-50 text-indigo-700 font-semibold">
                        {activeScene.badge}
                      </span>
                    </div>
                  </div>

                  {/* Interactive Scenario Switcher Tabs */}
                  <div className="flex items-center gap-1.5 overflow-x-auto px-3.5 py-2.5 border-b border-slate-100 bg-white">
                    {HERO_SCENES.map((tab) => {
                      const active = tab.id === activeScene.id;
                      return (
                        <button
                          key={tab.id}
                          type="button"
                          onClick={() => setActiveSceneId(tab.id)}
                          className={`shrink-0 px-3 py-1.5 rounded-lg text-xs font-semibold transition-all cursor-pointer ${
                            active
                              ? 'bg-indigo-600 text-white shadow-xs'
                              : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900'
                          }`}
                        >
                          {tab.label}
                        </button>
                      );
                    })}
                  </div>

                  {/* Live Document Preview + Docked AI Assistant Strip */}
                  <div className="p-4 sm:p-5 bg-[#f8fafc] bg-[radial-gradient(#e2e8f0_1px,transparent_1px)] [background-size:18px_18px] space-y-3.5">
                    <HeroInteractiveSheet sceneId={activeScene.id} />

                    {/* Integrated AI Co-Designer Action Bar */}
                    <div className="rounded-xl border border-indigo-200/80 bg-white p-3.5 shadow-2xs flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                      <div className="flex items-start gap-2.5 min-w-0">
                        <span className="w-7 h-7 rounded-lg bg-indigo-600 text-white flex items-center justify-center shrink-0 mt-0.5">
                          <Sparkles size={14} />
                        </span>
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <span className="text-xs font-bold text-slate-900">
                              Tokeny AI 报表顾问
                            </span>
                            <span className="text-[10px] px-1.5 py-0.5 rounded bg-emerald-50 text-emerald-700 font-semibold">
                              已自动排版
                            </span>
                          </div>
                          <p className="text-[11px] text-slate-600 mt-0.5 line-clamp-1">
                            “{activeScene.aiPrompt}”
                          </p>
                          <p className="text-[11px] text-indigo-700 font-medium mt-0.5 line-clamp-1">
                            ✓ {activeScene.aiReply}
                          </p>
                        </div>
                      </div>

                      <button
                        type="button"
                        onClick={() => onNavigate(`/editor/${activeScene.templateId}`)}
                        className="shrink-0 h-8 px-3.5 rounded-lg bg-indigo-600 hover:bg-indigo-700 text-white text-xs font-semibold inline-flex items-center justify-center gap-1.5 cursor-pointer transition-colors"
                      >
                        <span>使用此样板</span>
                        <ArrowRight size={13} />
                      </button>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            {/* Commercial Value & Trust Metrics Ribbon */}
            <div className="mt-14 pt-8 border-t border-slate-200/80 grid grid-cols-2 lg:grid-cols-4 gap-6">
              {[
                {
                  val: '39+ 标准样板',
                  label: '覆盖财务、供应链、物流、医疗七大行业',
                },
                {
                  val: '100% 零水印',
                  label: '商用级高清矢量 PDF 与原生带公式 Excel 导出',
                },
                {
                  val: '百单秒级合单',
                  label: '上传业务 Excel 表格一键批量套打连续出单',
                },
                {
                  val: '一号全生态互通',
                  label: '共享 Tokeny 统一企业身份与通用 AI 算力积分',
                },
              ].map((m) => (
                <div key={m.val} className="flex flex-col">
                  <span className="text-xl sm:text-2xl font-extrabold tracking-tight text-slate-900">
                    {m.val}
                  </span>
                  <span className="mt-1 text-xs text-slate-500 leading-relaxed">{m.label}</span>
                </div>
              ))}
            </div>
          </div>
        </section>

        {/* 3. Commercial Bento Feature Showcase (#features) */}
        <section id="features" className="py-20 px-6 max-w-7xl mx-auto">
          <div className="max-w-2xl mb-12">
            <div className="inline-flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-indigo-600">
              <Sparkles size={13} />
              <span>企业级核心能力</span>
            </div>
            <h2 className="mt-2 text-2xl sm:text-3xl font-extrabold tracking-tight text-slate-950">
              把繁琐的制表、核对与套打，交给现代化的云工作台
            </h2>
            <p className="mt-2.5 text-sm text-slate-600 leading-relaxed">
              兼顾中国企业特有的复杂多级汇总表格规范与实体单据打印精度，让业务人员零门槛做出专业级交付件。
            </p>
          </div>

          {/* Asymmetric Bento Grid */}
          <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
            {/* Flagship Bento 1 (7 cols): Chinese Complex Report Engine */}
            <div className="lg:col-span-7 rounded-2xl bg-white border border-slate-200/90 p-6 sm:p-7 shadow-2xs flex flex-col justify-between hover:border-indigo-300 transition-colors">
              <div>
                <div className="inline-flex items-center gap-2 px-2.5 py-1 rounded-lg bg-indigo-50 text-indigo-700 text-xs font-semibold mb-4">
                  <FileSpreadsheet size={15} />
                  <span>中国式复杂报表设计</span>
                </div>
                <h3 className="text-lg sm:text-xl font-bold text-slate-900">
                  双向动态展开、斜线表头与财务公式一键搞定
                </h3>
                <p className="mt-2 text-xs sm:text-sm text-slate-600 leading-relaxed">
                  轻松编排纵向分组自动合并、横向周期动态扩展、多数据源并排对比表。内置本页小计、人民币大写金额转换与业绩异常红绿高亮。
                </p>
              </div>

              <div className="mt-6 rounded-xl border border-slate-200 bg-slate-50/80 p-3.5 grid grid-cols-1 sm:grid-cols-3 gap-2.5 text-xs">
                <div className="rounded-lg bg-white border border-slate-200/80 p-3">
                  <div className="font-bold text-slate-900">多级分组自动合并</div>
                  <div className="text-[11px] text-slate-500 mt-1">大区 → 省市 → 门店层级自动汇总</div>
                </div>
                <div className="rounded-lg bg-white border border-slate-200/80 p-3">
                  <div className="font-bold text-slate-900">财务专属函数库</div>
                  <div className="text-[11px] text-slate-500 mt-1">大写金额、跨页小计、同期占比</div>
                </div>
                <div className="rounded-lg bg-white border border-slate-200/80 p-3">
                  <div className="font-bold text-slate-900">内嵌经营图表</div>
                  <div className="text-[11px] text-slate-500 mt-1">柱状、折线与构成图随数据联动</div>
                </div>
              </div>
            </div>

            {/* Flagship Bento 2 (5 cols): AI Photo-to-Form & Co-pilot */}
            <div className="lg:col-span-5 rounded-2xl bg-gradient-to-br from-indigo-950 via-slate-900 to-indigo-900 text-white p-6 sm:p-7 shadow-md flex flex-col justify-between">
              <div>
                <div className="inline-flex items-center gap-2 px-2.5 py-1 rounded-lg bg-white/10 border border-white/15 text-indigo-200 text-xs font-semibold mb-4">
                  <ScanLine size={15} />
                  <span>AI 智能识图与自然语言制表</span>
                </div>
                <h3 className="text-lg sm:text-xl font-bold">
                  纸质单据拍照即还原，一句话调整整表格式
                </h3>
                <p className="mt-2 text-xs sm:text-sm text-slate-300 leading-relaxed">
                  上传现有纸质送货单、发票或老旧报表截图，Tokeny AI 助手自动识别表头结构与填写栏位；对话即可增删列、写汇总公式。
                </p>
              </div>

              <div className="mt-6 rounded-xl bg-white/10 border border-white/15 p-3.5 space-y-2 text-xs">
                <div className="flex items-center justify-between text-indigo-200 text-[11px]">
                  <span>纸质单据扫描件 → 可编辑模板</span>
                  <span className="px-2 py-0.5 rounded bg-emerald-500/20 text-emerald-300 font-semibold">
                    免手工画表
                  </span>
                </div>
                <div className="h-1.5 w-full rounded-full bg-white/15 overflow-hidden">
                  <div className="h-full w-4/5 rounded-full bg-gradient-to-r from-indigo-400 to-emerald-400" />
                </div>
                <div className="text-[11px] text-slate-300">
                  共享账户通用积分，免填任何第三方密钥，开箱即用
                </div>
              </div>
            </div>

            {/* Bento 3 (4 cols): Precision Physical Form Printing */}
            <div className="lg:col-span-4 rounded-2xl bg-white border border-slate-200/90 p-6 shadow-2xs hover:border-indigo-300 transition-colors">
              <div className="w-10 h-10 rounded-xl bg-amber-50 border border-amber-200/70 text-amber-600 flex items-center justify-center mb-4">
                <Stamp size={20} />
              </div>
              <h3 className="text-base font-bold text-slate-900">实体票据校准与电子印章</h3>
              <p className="mt-2 text-xs text-slate-600 leading-relaxed">
                导入实体票据扫描底图辅助对齐，支持打印机进纸偏移微调、一维条码、二维码与透明背景电子印章叠印，套打分毫不差。
              </p>
            </div>

            {/* Bento 4 (4 cols): Excel Batch Merge */}
            <div className="lg:col-span-4 rounded-2xl bg-white border border-slate-200/90 p-6 shadow-2xs hover:border-indigo-300 transition-colors">
              <div className="w-10 h-10 rounded-xl bg-emerald-50 border border-emerald-200/70 text-emerald-600 flex items-center justify-center mb-4">
                <Layers size={20} />
              </div>
              <h3 className="text-base font-bold text-slate-900">Excel 批量合单高速出单</h3>
              <p className="mt-2 text-xs text-slate-600 leading-relaxed">
                直接拖入日常业务的 `.xlsx` 或 `.csv` 明细表，自动映射模板字段，一键合并输出为单份多页高清无水印打印文件。
              </p>
            </div>

            {/* Bento 5 (4 cols): Business System Integration */}
            <div className="lg:col-span-4 rounded-2xl bg-white border border-slate-200/90 p-6 shadow-2xs hover:border-indigo-300 transition-colors">
              <div className="w-10 h-10 rounded-xl bg-sky-50 border border-sky-200/70 text-sky-600 flex items-center justify-center mb-4">
                <BarChart3 size={20} />
              </div>
              <h3 className="text-base font-bold text-slate-900">企业数据源直连与系统集成</h3>
              <p className="mt-2 text-xs text-slate-600 leading-relaxed">
                支持接入企业业务数据库实时拉数预览，并提供按工作空间隔离的服务接口，轻松嵌入现有 ERP、WMS 与 OA 审批流程。
              </p>
            </div>
          </div>
        </section>

        {/* 4. Industry & Department Solutions Tabs (商业解决方案专区) */}
        <section className="py-20 px-6 bg-white border-y border-slate-200/80">
          <div className="max-w-7xl mx-auto">
            <div className="flex flex-col md:flex-row md:items-end justify-between gap-4 mb-9">
              <div>
                <div className="text-xs font-bold uppercase tracking-wider text-indigo-600">
                  行业与部门解决方案
                </div>
                <h2 className="mt-2 text-2xl sm:text-3xl font-extrabold tracking-tight text-slate-950">
                  深入一线业务场景的标准化出单方案
                </h2>
              </div>
              <div className="flex flex-wrap gap-2">
                {SOLUTIONS.map((sol) => {
                  const Icon = sol.icon;
                  const active = sol.id === activeSolution.id;
                  return (
                    <button
                      key={sol.id}
                      type="button"
                      onClick={() => setActiveSolutionId(sol.id)}
                      className={`inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl text-xs font-semibold border transition-all cursor-pointer ${
                        active
                          ? 'bg-indigo-600 text-white border-indigo-600 shadow-xs'
                          : 'bg-slate-50 text-slate-700 border-slate-200 hover:bg-white hover:border-indigo-300'
                      }`}
                    >
                      <Icon size={14} />
                      <span>{sol.team}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="rounded-2xl border border-slate-200 bg-[#f8fafc] p-6 sm:p-8 lg:p-10 grid grid-cols-1 lg:grid-cols-12 gap-8 items-center">
              <div className="lg:col-span-7 space-y-5">
                <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full bg-indigo-50 border border-indigo-200/80 text-indigo-700 text-xs font-semibold">
                  {activeSolution.team}
                </span>
                <h3 className="text-xl sm:text-2xl font-extrabold text-slate-950 leading-snug">
                  {activeSolution.headline}
                </h3>
                <p className="text-sm text-slate-600 leading-relaxed">{activeSolution.pain}</p>

                <ul className="space-y-2.5 pt-1">
                  {activeSolution.outcomes.map((item) => (
                    <li key={item} className="flex items-start gap-2.5 text-xs sm:text-sm text-slate-700">
                      <span className="w-5 h-5 rounded-full bg-emerald-100 text-emerald-700 flex items-center justify-center shrink-0 mt-0.5">
                        <Check size={12} />
                      </span>
                      <span>{item}</span>
                    </li>
                  ))}
                </ul>

                <div className="pt-2">
                  <button
                    type="button"
                    onClick={() => onNavigate(`/editor/${activeSolution.templateId}`)}
                    className="h-10 px-5 rounded-xl bg-indigo-600 hover:bg-indigo-700 text-white text-xs font-semibold inline-flex items-center gap-2 cursor-pointer transition-colors"
                  >
                    <span>{activeSolution.ctaLabel}</span>
                    <ArrowRight size={14} />
                  </button>
                </div>
              </div>

              <div className="lg:col-span-5 rounded-2xl bg-white border border-slate-200/90 p-6 shadow-sm">
                <div className="text-xs font-bold text-slate-500 uppercase tracking-wider mb-3.5">
                  该场景高频交付单据
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                  {activeSolution.deliverables.map((doc) => (
                    <div
                      key={doc}
                      onClick={() => onNavigate('/workspace')}
                      className="rounded-xl border border-slate-200/90 bg-slate-50/70 hover:bg-indigo-50/50 hover:border-indigo-300 p-3.5 flex items-center gap-2.5 cursor-pointer transition-colors"
                    >
                      <FileCheck2 size={16} className="text-indigo-600 shrink-0" />
                      <span className="text-xs font-semibold text-slate-800">{doc}</span>
                    </div>
                  ))}
                </div>
                <div className="mt-4 pt-4 border-t border-slate-100 flex items-center justify-between text-xs text-slate-500">
                  <span>全部模板均支持自定义企业 Logo 与栏位</span>
                  <button
                    type="button"
                    onClick={() => onNavigate('/workspace/samples')}
                    className="font-semibold text-indigo-600 hover:text-indigo-700 inline-flex items-center gap-0.5 cursor-pointer"
                  >
                    <span>全部样板</span>
                    <ArrowUpRight size={13} />
                  </button>
                </div>
              </div>
            </div>
          </div>
        </section>

        {/* 5. Visual Industry Template Showroom (#templates) */}
        <section id="templates" className="py-20 px-6 max-w-7xl mx-auto">
          <div className="flex flex-col sm:flex-row sm:items-end justify-between gap-4 mb-10">
            <div>
              <span className="text-xs font-bold uppercase tracking-wider text-indigo-600">
                行业标准模板中心
              </span>
              <h2 className="mt-2 text-2xl sm:text-3xl font-extrabold tracking-tight text-slate-950">
                39+ 套行业精选报表与单据样板，即点即用
              </h2>
              <p className="mt-2 text-sm text-slate-600">
                预置标准纸张尺寸、打印边距、金额汇总公式与演示数据，点击即可进入操作台替换企业名称出单。
              </p>
            </div>
            <button
              type="button"
              onClick={() => onNavigate('/workspace/samples')}
              className="tk-btn-outline self-start sm:self-auto"
            >
              <span>进入工作台浏览全部模板</span>
              <ArrowRight size={14} />
            </button>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6">
            {SHOWCASE_TEMPLATES.map((item) => (
              <article
                key={item.id}
                onClick={() => onNavigate(`/editor/${item.id}`)}
                className="group rounded-2xl border border-slate-200/90 bg-white hover:border-indigo-400 hover:shadow-xl hover:shadow-indigo-950/5 overflow-hidden flex flex-col cursor-pointer transition-all duration-200 hover:-translate-y-0.5"
              >
                {/* Miniature Document Preview Stage */}
                <div className="relative h-44 w-full bg-slate-100/80 border-b border-slate-100 p-3.5">
                  <TemplateVisualThumb kind={item.kind} />
                  <div className="absolute inset-0 bg-slate-950/45 backdrop-blur-[1.5px] opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center">
                    <span className="h-9 px-4 rounded-xl bg-indigo-600 text-white text-xs font-semibold inline-flex items-center gap-1.5 shadow-md">
                      <span>使用此模板制作</span>
                      <ArrowRight size={13} />
                    </span>
                  </div>
                </div>

                <div className="p-5 flex-1 flex flex-col justify-between">
                  <div>
                    <div className="flex items-center justify-between gap-2 mb-2.5">
                      <span className="text-[11px] font-semibold text-indigo-700 bg-indigo-50 px-2.5 py-0.5 rounded-full border border-indigo-200/60">
                        {item.category}
                      </span>
                      <span className="text-[11px] font-mono text-slate-500">{item.paper}</span>
                    </div>
                    <h3 className="text-[15px] font-bold text-slate-900 group-hover:text-indigo-600 transition-colors">
                      {item.name}
                    </h3>
                    <p className="mt-1.5 text-xs text-slate-600 leading-relaxed">{item.desc}</p>
                  </div>

                  <div className="mt-4 pt-3 border-t border-slate-100 flex items-center justify-between text-xs">
                    <span className="text-slate-500 font-medium">{item.highlight}</span>
                    <span className="font-semibold text-indigo-600 inline-flex items-center gap-1">
                      立即编辑 <ArrowUpRight size={13} />
                    </span>
                  </div>
                </div>
              </article>
            ))}
          </div>
        </section>

        {/* 6. Transparent Commercial Service Plans & Enterprise Assurance */}
        <section className="py-20 px-6 bg-white border-y border-slate-200/80">
          <div className="max-w-6xl mx-auto">
            <div className="text-center max-w-2xl mx-auto mb-12">
              <span className="text-xs font-bold uppercase tracking-wider text-indigo-600">
                商业服务与权益方案
              </span>
              <h2 className="mt-2 text-2xl sm:text-3xl font-extrabold tracking-tight text-slate-950">
                核心制表与批量导出永久免费，AI 算力全生态按需共享
              </h2>
              <p className="mt-2.5 text-sm text-slate-600">
                拒绝强制打水印与高昂年费捆绑，清晰透明的现代云服务计费体验。
              </p>
            </div>

            <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
              {/* Plan 1: Free Core Workbench */}
              <div className="rounded-2xl border border-slate-200 bg-[#f8fafc] p-7 flex flex-col justify-between">
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-bold text-slate-900">专业报表工作台</span>
                    <span className="px-2.5 py-0.5 rounded-full bg-emerald-50 border border-emerald-200 text-emerald-700 text-xs font-semibold">
                      注册即享
                    </span>
                  </div>
                  <div className="mt-4 flex items-baseline gap-1.5">
                    <span className="text-3xl font-extrabold text-slate-950">¥0</span>
                    <span className="text-xs text-slate-500">/ 核心设计、套打与无水印导出永久免费</span>
                  </div>
                  <ul className="mt-6 space-y-3 text-xs sm:text-sm text-slate-700">
                    <li className="flex items-center gap-2.5">
                      <CheckCircle2 size={16} className="text-emerald-500 shrink-0" />
                      <span>网格动态报表与单据套打双设计器全功能开放</span>
                    </li>
                    <li className="flex items-center gap-2.5">
                      <CheckCircle2 size={16} className="text-emerald-500 shrink-0" />
                      <span>39+ 行业精选样板库与 Excel / CSV 批量合并套打</span>
                    </li>
                    <li className="flex items-center gap-2.5">
                      <CheckCircle2 size={16} className="text-emerald-500 shrink-0" />
                      <span>高清矢量 PDF 与带格式 Excel 导出（100% 无强制水印）</span>
                    </li>
                    <li className="flex items-center gap-2.5">
                      <CheckCircle2 size={16} className="text-emerald-500 shrink-0" />
                      <span>专属云端工作空间与模板历史版本回溯</span>
                    </li>
                  </ul>
                </div>
                <button
                  type="button"
                  onClick={() => onNavigate('/workspace')}
                  className="mt-7 w-full h-11 rounded-xl bg-slate-900 hover:bg-slate-800 text-white text-sm font-semibold cursor-pointer transition-colors"
                >
                  免费进入工作台
                </button>
              </div>

              {/* Plan 2: Tokeny AI Credits */}
              <div className="rounded-2xl border-2 border-indigo-500 bg-white p-7 shadow-lg shadow-indigo-950/5 flex flex-col justify-between">
                <div>
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-bold text-indigo-950">Tokeny AI 通用算力会员</span>
                    <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full bg-amber-50 border border-amber-200 text-amber-800 text-xs font-semibold">
                      <Coins size={12} className="text-amber-500" />
                      全生态通用积分
                    </span>
                  </div>
                  <div className="mt-4 flex items-baseline gap-1.5">
                    <span className="text-3xl font-extrabold text-slate-950">按需共享</span>
                    <span className="text-xs text-slate-500">/ 一个积分池畅通 Tokeny 全部应用</span>
                  </div>
                  <ul className="mt-6 space-y-3 text-xs sm:text-sm text-slate-700">
                    <li className="flex items-center gap-2.5">
                      <CheckCircle2 size={16} className="text-indigo-600 shrink-0" />
                      <span>自然语言对话自动生成复杂交叉报表与汇总公式</span>
                    </li>
                    <li className="flex items-center gap-2.5">
                      <CheckCircle2 size={16} className="text-indigo-600 shrink-0" />
                      <span>纸质单据、发票或表格截图拍照一键智能还原模板</span>
                    </li>
                    <li className="flex items-center gap-2.5">
                      <CheckCircle2 size={16} className="text-indigo-600 shrink-0" />
                      <span>零配置直连官方多款旗舰模型，无需自备第三方密钥</span>
                    </li>
                    <li className="flex items-center gap-2.5">
                      <CheckCircle2 size={16} className="text-indigo-600 shrink-0" />
                      <span>账户积分在墨格、序格、光格、绘界与桌面端通用永不过期</span>
                    </li>
                  </ul>
                </div>
                <a
                  href={effectiveRecharge}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="mt-7 w-full h-11 rounded-xl text-white text-sm font-semibold inline-flex items-center justify-center gap-2 transition-opacity hover:opacity-95"
                  style={{ background: 'var(--tk-brand-gradient)' }}
                >
                  <span>了解 Tokeny 会员与积分方案</span>
                  <ExternalLink size={14} />
                </a>
              </div>
            </div>

            {/* Enterprise Security Commitment Strip */}
            <div className="mt-8 rounded-2xl border border-slate-200 bg-slate-50/80 px-6 py-4 grid grid-cols-1 md:grid-cols-3 gap-4 text-xs text-slate-600">
              <div className="flex items-center gap-2.5">
                <ShieldCheck size={17} className="text-indigo-600 shrink-0" />
                <span>
                  <strong className="text-slate-900">独立空间数据隔离：</strong>
                  企业模板、数据源凭证与出单记录按租户严格隔离保护
                </span>
              </div>
              <div className="flex items-center gap-2.5">
                <Lock size={17} className="text-indigo-600 shrink-0" />
                <span>
                  <strong className="text-slate-900">全链路加密传输：</strong>
                  采用统一单点登录授权与 HTTPS 加密保护商业敏感账表
                </span>
              </div>
              <div className="flex items-center gap-2.5">
                <Award size={17} className="text-indigo-600 shrink-0" />
                <span>
                  <strong className="text-slate-900">商业交付标准：</strong>
                  零广告干扰、零导出水印，直接满足财务审计与对外交付要求
                </span>
              </div>
            </div>
          </div>
        </section>

        {/* 7. Tokeny Cloud Ecosystem Matrix (#ecosystem) */}
        <section id="ecosystem" className="py-20 px-6 max-w-7xl mx-auto">
          <div className="text-center max-w-2xl mx-auto mb-12">
            <span className="text-xs font-bold uppercase tracking-wider text-indigo-600">
              Tokeny 生产力套件矩阵
            </span>
            <h2 className="mt-2 text-2xl sm:text-3xl font-extrabold tracking-tight text-slate-950">
              一个统一账号，协同驱动四款企业级智能云应用
            </h2>
            <p className="mt-2.5 text-sm text-slate-600">
              从复杂报表、项目排期到架构设计与商业影像，共享同一套身份认证与通用 AI 积分体系。
            </p>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-5">
            {TOKENY_APPS.map((app) => {
              const isCurrent = app.id === 'inkgrid';
              return (
                <div
                  key={app.id}
                  className={`rounded-2xl border p-5 flex flex-col justify-between transition-all ${
                    isCurrent
                      ? 'bg-indigo-50/60 border-indigo-300 ring-1 ring-indigo-500/15'
                      : 'bg-white border-slate-200 hover:border-indigo-300 hover:shadow-md'
                  }`}
                >
                  <div>
                    <div className="flex items-center justify-between gap-2 mb-3">
                      <TokenyLogoMark size={28} />
                      {isCurrent ? (
                        <span className="text-[11px] font-semibold px-2 py-0.5 rounded-full bg-indigo-600 text-white">
                          当前应用
                        </span>
                      ) : (
                        <span className="text-[11px] font-medium px-2 py-0.5 rounded-full bg-slate-100 text-slate-600">
                          Tokeny 云服务
                        </span>
                      )}
                    </div>
                    <h3 className="text-base font-bold text-slate-900">{app.name}</h3>
                    <p className="mt-1.5 text-xs text-slate-600 leading-relaxed">
                      {app.description}
                    </p>
                  </div>

                  <div className="mt-5 pt-3 border-t border-slate-200/70">
                    {isCurrent ? (
                      <button
                        type="button"
                        onClick={() => onNavigate('/workspace')}
                        className="w-full h-8 rounded-lg bg-indigo-600 hover:bg-indigo-700 text-white text-xs font-semibold inline-flex items-center justify-center gap-1.5 cursor-pointer"
                      >
                        <span>进入墨格工作台</span>
                        <ArrowRight size={13} />
                      </button>
                    ) : (
                      <a
                        href={app.href}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="w-full h-8 rounded-lg border border-slate-200 bg-white hover:bg-slate-50 text-slate-700 text-xs font-semibold inline-flex items-center justify-center gap-1.5 transition-colors"
                      >
                        <span>前往 {app.shortName}</span>
                        <ExternalLink size={13} />
                      </a>
                    )}
                  </div>
                </div>
              );
            })}
          </div>

          {/* Closing Executive Conversion Banner */}
          <div className="mt-14 rounded-2xl bg-gradient-to-r from-slate-950 via-indigo-950 to-slate-900 text-white p-8 sm:p-10 flex flex-col md:flex-row items-start md:items-center justify-between gap-6 shadow-xl">
            <div>
              <h3 className="text-xl sm:text-2xl font-extrabold tracking-tight">
                立即开启高效、精准的企业报表与单据体验
              </h3>
              <p className="mt-1.5 text-xs sm:text-sm text-slate-300">
                使用 Tokeny 账号一键授权即可进入专属工作台，39+ 套行业标准模板随时调用。
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-3 shrink-0">
              <button
                type="button"
                onClick={() => onNavigate('/workspace')}
                className="h-11 px-6 rounded-xl text-white text-sm font-semibold inline-flex items-center gap-2 cursor-pointer transition-opacity hover:opacity-95"
                style={{ background: 'var(--tk-brand-gradient)' }}
              >
                <span>免费进入工作台</span>
                <ArrowRight size={15} />
              </button>
              <button
                type="button"
                onClick={() => onNavigate('/editor')}
                className="h-11 px-5 rounded-xl bg-white/10 hover:bg-white/15 border border-white/15 text-white text-sm font-semibold cursor-pointer transition-colors"
              >
                打开在线操作台
              </button>
            </div>
          </div>
        </section>
      </main>

      {/* 8. Locked Dark 4-Column Ecosystem Footer */}
      <TokenyLandingFooter onNavigate={onNavigate} rechargeUrl={effectiveRecharge} />
    </div>
  );
};
