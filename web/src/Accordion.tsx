// 基于 coss ui 的 Accordion，使用本站的 Sunbeam 色板和 Kubai 图标。
import type { ReactNode } from 'react';
import { Accordion as Primitive } from '@base-ui/react/accordion';
import ChevronDown from 'kubai-icons-react/line/icons/chevron-down';

export function Accordion({ children }: { children: ReactNode }) {
  return <Primitive.Root multiple data-slot="accordion">{children}</Primitive.Root>;
}

export function Question({ title, children }: { title: string; children: ReactNode }) {
  return <Primitive.Item data-slot="accordion-item">
    <Primitive.Header>
      <Primitive.Trigger data-slot="accordion-trigger">
        {title}
        <ChevronDown aria-hidden="true" data-slot="accordion-indicator"/>
      </Primitive.Trigger>
    </Primitive.Header>
    <Primitive.Panel data-slot="accordion-panel"><div>{children}</div></Primitive.Panel>
  </Primitive.Item>;
}
