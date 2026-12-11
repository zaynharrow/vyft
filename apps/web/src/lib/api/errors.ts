import type { ErrorCode } from "./types";

export class ApiError extends Error {
  code: ErrorCode;
  status: number;

  constructor(code: ErrorCode, message: string, status = 0) {
    super(message);
    this.code = code;
    this.status = status;
    this.name = "ApiError";
  }
}
