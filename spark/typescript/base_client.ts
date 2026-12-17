import { z } from "zod";

export function createApiResponse<
  Data extends z.ZodType,
  ErrorExtra extends z.ZodType,
>(data: Data, errorExtra: ErrorExtra) {
  return z.discriminatedUnion("success", [
    z.object({ success: z.literal(true), data }),
    z.object({
      success: z.literal(false),
      error: z.object({
        code: z.number(),
        message: z.string(),
        type: z.string(),
        extra: errorExtra,
      }),
    }),
  ]);
}

export function createUrl(base: string, endpoint: string) {
  return new URL(base + endpoint);
}

export type ExtraOptions = {
  headers?: Record<string, string>;
  query?: Record<string, string | string[] | undefined>;
};

export const ValidationSourceSchema = z.enum([
  "query",
  "path",
  "header",
  "body",
  "form",
]);
export type ValidationSource = z.infer<typeof ValidationSourceSchema>;

export const ValidationIssueSchema = z.object({
  source: ValidationSourceSchema,
  field: z.string(),
  code: z.string(),
  message: z.string(),
  params: z.record(z.string(), z.unknown()).optional(),
});
export type ValidationIssue = z.infer<typeof ValidationIssueSchema>;

export const ValidationDetailsSchema = z.object({
  issues: z.array(ValidationIssueSchema),
});
export type ValidationDetails = z.infer<typeof ValidationDetailsSchema>;

export function validationIssuesFromError(error: {
  type?: string;
  extra?: unknown;
}): ValidationIssue[] {
  if (error?.type !== "VALIDATION_ERROR") return [];
  const parsed = ValidationDetailsSchema.safeParse(error.extra);
  return parsed.success ? parsed.data.issues : [];
}

export class ApiError extends Error {
  code: number;
  type: string;
  extra?: unknown;

  constructor(code: number, type: string, message: string, extra?: unknown) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.type = type;
    this.extra = extra;
  }

  isType(type: string): boolean {
    return this.type === type;
  }

  get isValidationError(): boolean {
    return this.type === "VALIDATION_ERROR";
  }

  validationIssues(): ValidationIssue[] {
    return validationIssuesFromError(this);
  }
}

export type SSEEvent = {
  id: string;
  event: string;
  data: string;
  retry?: number;
};

export class SSEStream implements AsyncIterable<SSEEvent> {
  private readonly controller: AbortController;
  private readonly reader: ReadableStreamDefaultReader<Uint8Array>;
  private readonly decoder = new TextDecoder();
  private buffer = "";
  private pending: SSEEvent[] = [];
  private dataLines: string[] = [];
  private eventName = "";
  private eventId = "";
  private retry: number | undefined;
  private hasField = false;
  private closed = false;

  constructor(controller: AbortController, body: ReadableStream<Uint8Array>) {
    this.controller = controller;
    this.reader = body.getReader();
  }

  close(): void {
    if (this.closed) return;
    this.closed = true;
    this.controller.abort();
    void this.reader.cancel();
  }

  async *[Symbol.asyncIterator](): AsyncGenerator<SSEEvent, void, void> {
    try {
      while (true) {
        while (this.pending.length > 0) {
          yield this.pending.shift()!;
        }
        if (this.closed) {
          return;
        }

        const { value, done } = await this.reader.read();
        if (done) {
          this.buffer += this.decoder.decode();
          this.parseBuffer(true);
          while (this.pending.length > 0) {
            yield this.pending.shift()!;
          }
          return;
        }
        if (value) {
          this.buffer += this.decoder.decode(value, { stream: true });
          this.parseBuffer(false);
        }
      }
    } catch (error) {
      if (this.closed) return;
      throw error;
    } finally {
      this.closed = true;
      this.reader.releaseLock();
    }
  }

  private parseBuffer(finalChunk: boolean) {
    while (true) {
      const idx = this.buffer.indexOf("\n");
      if (idx < 0) break;
      const line = this.buffer.slice(0, idx);
      this.buffer = this.buffer.slice(idx + 1);
      this.parseLine(line);
    }
    if (finalChunk) {
      if (this.buffer.length > 0) {
        this.parseLine(this.buffer);
        this.buffer = "";
      }
      this.dispatch();
    }
  }

  private parseLine(raw: string) {
    const line = raw.endsWith("\r") ? raw.slice(0, -1) : raw;
    if (line === "") {
      this.dispatch();
      return;
    }
    if (line.startsWith(":")) return;

    let field = line;
    let value = "";
    const idx = line.indexOf(":");
    if (idx >= 0) {
      field = line.slice(0, idx);
      value = line.slice(idx + 1);
      if (value.startsWith(" ")) value = value.slice(1);
    }

    switch (field) {
      case "data":
        this.dataLines.push(value);
        this.hasField = true;
        break;
      case "event":
        this.eventName = value;
        this.hasField = true;
        break;
      case "id":
        this.eventId = value;
        this.hasField = true;
        break;
      case "retry": {
        const ms = Number.parseInt(value, 10);
        if (!Number.isNaN(ms) && ms >= 0) {
          this.retry = ms;
          this.hasField = true;
        }
        break;
      }
    }
  }

  private dispatch() {
    if (!this.hasField) return;
    const event: SSEEvent = {
      id: this.eventId,
      event: this.eventName || "message",
      data: this.dataLines.join("\n"),
    };
    if (this.retry !== undefined) {
      event.retry = this.retry;
    }
    this.pending.push(event);
    this.dataLines = [];
    this.eventName = "";
    this.eventId = "";
    this.retry = undefined;
    this.hasField = false;
  }
}

export class BaseApiClient {
  baseUrl: string;
  headers: Map<string, string>;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
    this.headers = new Map<string, string>();
  }

  private getInitialHeaders() {
    const headers: Record<string, string> = {};

    this.headers.forEach((v, k) => {
      headers[k] = v;
    });

    return headers;
  }

  async request<
    DataSchema extends z.ZodType,
    ErrorExtraSchema extends z.ZodType,
  >(
    endpoint: string,
    method: string,
    dataSchema: DataSchema,
    errorExtraSchema: ErrorExtraSchema,
    body?: unknown,
    extra?: ExtraOptions,
  ) {
    const url = createUrl(this.baseUrl, endpoint);
    const headers = this.getInitialHeaders();

    if (body) {
      headers["Content-Type"] = "application/json";
    }

    if (extra) {
      if (extra.headers) {
        for (const [key, value] of Object.entries(extra.headers)) {
          headers[key] = value;
        }
      }

      if (extra.query) {
        for (const [key, value] of Object.entries(extra.query)) {
          if (value === undefined) continue;
          if (Array.isArray(value)) {
            for (const item of value) {
              url.searchParams.append(key, item);
            }
          } else {
            url.searchParams.set(key, value);
          }
        }
      }
    }

    const res = await fetch(url, {
      method,
      headers,
      body: body ? JSON.stringify(body) : null,
    });

    const Schema = createApiResponse(dataSchema, errorExtraSchema);

    const data = await res.json();
    const parsedData = await Schema.parseAsync(data);

    return parsedData;
  }

  async requestRaw(
    endpoint: string,
    method: string,
    extra?: ExtraOptions,
  ): Promise<Response> {
    const url = createUrl(this.baseUrl, endpoint);
    const headers = this.getInitialHeaders();

    if (extra) {
      if (extra.headers) {
        for (const [key, value] of Object.entries(extra.headers)) {
          headers[key] = value;
        }
      }

      if (extra.query) {
        for (const [key, value] of Object.entries(extra.query)) {
          if (value === undefined) continue;
          if (Array.isArray(value)) {
            for (const item of value) {
              url.searchParams.append(key, item);
            }
          } else {
            url.searchParams.set(key, value);
          }
        }
      }
    }

    return fetch(url, {
      method,
      headers,
    });
  }

  async requestSSE(
    endpoint: string,
    method: string,
    extra?: ExtraOptions,
  ): Promise<SSEStream> {
    const url = createUrl(this.baseUrl, endpoint);
    const headers = this.getInitialHeaders();
    headers["Accept"] = "text/event-stream";

    if (extra) {
      if (extra.headers) {
        for (const [key, value] of Object.entries(extra.headers)) {
          headers[key] = value;
        }
      }

      if (extra.query) {
        for (const [key, value] of Object.entries(extra.query)) {
          if (value === undefined) continue;
          if (Array.isArray(value)) {
            for (const item of value) {
              url.searchParams.append(key, item);
            }
          } else {
            url.searchParams.set(key, value);
          }
        }
      }
    }

    const controller = new AbortController();
    const res = await fetch(url, {
      method,
      headers,
      signal: controller.signal,
    });

    if (res.status < 200 || res.status >= 300) {
      let data: unknown;
      try {
        data = await res.json();
      } catch {
        data = undefined;
      }

      const envelope = data as
        | {
            success?: boolean;
            error?: {
              code?: number;
              type?: string;
              message?: string;
              extra?: unknown;
            };
          }
        | undefined;

      if (envelope?.success === false && envelope.error != null) {
        throw new ApiError(
          envelope.error.code ?? res.status,
          envelope.error.type ?? "HTTP_ERROR",
          envelope.error.message ?? `unexpected response status: ${res.status}`,
          envelope.error.extra,
        );
      }

      throw new ApiError(
        res.status,
        "HTTP_ERROR",
        `unexpected response status: ${res.status}`,
      );
    }

    if (!res.body) {
      throw new ApiError(res.status, "STREAM_ERROR", "missing response body");
    }

    return new SSEStream(controller, res.body);
  }

  async requestForm<
    DataSchema extends z.ZodType,
    ErrorExtraSchema extends z.ZodType,
  >(
    endpoint: string,
    method: string,
    dataSchema: DataSchema,
    errorExtraSchema: ErrorExtraSchema,
    body: FormData,
    extra?: ExtraOptions,
  ) {
    const url = createUrl(this.baseUrl, endpoint);
    const headers = this.getInitialHeaders();

    if (extra) {
      if (extra.headers) {
        for (const [key, value] of Object.entries(extra.headers)) {
          headers[key] = value;
        }
      }

      if (extra.query) {
        for (const [key, value] of Object.entries(extra.query)) {
          if (value === undefined) continue;
          if (Array.isArray(value)) {
            for (const item of value) {
              url.searchParams.append(key, item);
            }
          } else {
            url.searchParams.set(key, value);
          }
        }
      }
    }

    const res = await fetch(url, {
      method,
      headers,
      body,
    });

    const Schema = createApiResponse(dataSchema, errorExtraSchema);

    const data = await res.json();
    const parsedData = await Schema.parseAsync(data);

    return parsedData;
  }
}
