export declare const DEFAULT_NONCE_SEED: 482917;
export declare const BIDI_RUNES: Set<string>;

export declare class RenSyntaxError extends Error {
  constructor(message: string);
}

export interface RenFence {
  nonce: string;
  lines: string[];
}

export interface RenBlock {
  directive: string;
  rawHeader: string;
  positionals: string[];
  attrs: Record<string, string>;
  lines: string[];
  fences: RenFence[];
}

export interface ParsedHeaderTokens {
  positionals: string[];
  attrs: Record<string, string>;
}

export interface ParsedEdge {
  direction: "<-" | "->";
  depth: number;
  body: string;
}

export interface CoverageResult {
  covered: boolean;
  turn: number;
}

export declare function parseHeaderTokens(raw: string): ParsedHeaderTokens;
export declare function parseEdgeDepth(line: string): ParsedEdge | null;
export declare function parseRen(text: string): RenBlock[];
export declare function pickSafeNonce(body: string, seed?: number | string): string;
export declare function writeNonceBlock(body: string, seed?: number | string): string;
export declare function sanitizeSingleLineValue(text: string): string;
export declare function sanitizeUntrustedSingleLine(text: string): string;
export declare function formatUntrustedLine(text: string): string;
export declare function capNonceOutputCleanly(out: string, maxBytes: number): string;
export declare function formatElisionStub(start: number, end: number, turn: number): string;

export declare class ReadIntervalLedger {
  constructor();
  record(
    side: string,
    filePath: string,
    start: number,
    end: number,
    turn: number,
    withComments?: boolean,
  ): void;
  markCompacted(compactionTurn: number): void;
  isCovered(
    side: string,
    filePath: string,
    start: number,
    end: number,
    requireComments?: boolean,
  ): CoverageResult;
}
