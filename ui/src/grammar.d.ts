// The parser that the plugin of @lezer/generator (vite.config.ts) compiles from a grammar.
declare module "*.grammar" {
  import type { LRParser } from "@lezer/lr";

  export const parser: LRParser;
}
