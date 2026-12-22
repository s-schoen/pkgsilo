import { renderChartSvg } from "@tanstack/charts/svg";
import { createSvgChartRenderer } from "@tanstack/charts/svg/renderer";

import type { BarChartItem } from "@/components/ui/chart/bar-chart-definition.ts";
import type { ChartScene, ChartValue, RenderChartSvgOptions } from "@tanstack/charts";

// The style that TanStack Charts writes on the root <svg> of its markup.
const inlineStyle = ' style="display:block;overflow:visible"';

// A chart's markup without that style: the library sets the markup through innerHTML, where the UI's
// Content-Security-Policy blocks a style attribute. bar-chart.module.css sets its two properties.
function renderSvg(scene: ChartScene, options: RenderChartSvgOptions): string {
  return renderChartSvg(scene, options).replace(inlineStyle, "");
}

// The library's SVG renderer on that markup.
export const chartRenderer = createSvgChartRenderer<BarChartItem, ChartValue, ChartValue>(
  renderSvg,
);
