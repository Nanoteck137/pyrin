import 'dart:async';
import 'dart:convert';

import 'package:result_dart/result_dart.dart';
import 'package:dio/dio.dart';

typedef FormDataType = FormData;

class ApiError {
  const ApiError(this.type, this.code, this.message, {this.extra});

  final String type;
  final int code;
  final String message;
  final dynamic extra;

  bool isType(String errorType) => type == errorType;

  bool get isValidationError => type == "VALIDATION_ERROR";

  List<ValidationIssue> get validationIssues {
    if (!isValidationError || extra is! Map) {
      return const [];
    }
    return ValidationDetails.fromJson(
      Map<String, dynamic>.from(extra as Map),
    ).issues;
  }
}

class ValidationIssue {
  const ValidationIssue({
    required this.source,
    required this.field,
    required this.code,
    required this.message,
    this.params,
  });

  final String source;
  final String field;
  final String code;
  final String message;
  final Map<String, dynamic>? params;

  factory ValidationIssue.fromJson(Map<String, dynamic> json) {
    final rawParams = json["params"];
    return ValidationIssue(
      source: json["source"] as String? ?? "",
      field: json["field"] as String? ?? "",
      code: json["code"] as String? ?? "",
      message: json["message"] as String? ?? "",
      params: rawParams is Map
          ? Map<String, dynamic>.from(rawParams)
          : null,
    );
  }
}

class ValidationDetails {
  const ValidationDetails({required this.issues});

  final List<ValidationIssue> issues;

  factory ValidationDetails.fromJson(Map<String, dynamic> json) {
    final rawIssues = json["issues"];
    final issues = rawIssues is List
        ? rawIssues
            .whereType<Map>()
            .map(
              (item) => ValidationIssue.fromJson(
                Map<String, dynamic>.from(item),
              ),
            )
            .toList()
        : <ValidationIssue>[];
    return ValidationDetails(issues: issues);
  }
}

class RawResponse {
  const RawResponse({
    required this.statusCode,
    required this.headers,
    this.contentType,
    this.body,
  });

  final int statusCode;
  final Map<String, List<String>> headers;
  final String? contentType;
  final ResponseBody? body;
}

class NoBody {}

class RequestOptions {
  Map<String, dynamic>? headers;
  Map<String, dynamic>? query;

  RequestOptions({this.query, this.headers});
}

class SSEEvent {
  const SSEEvent({
    required this.id,
    required this.event,
    required this.data,
    this.retry,
  });

  final String id;
  final String event;
  final String data;
  final int? retry;
}

class SSEStream {
  SSEStream(this._events, this._close);

  final Stream<SSEEvent> _events;
  final Future<void> Function() _close;

  Stream<SSEEvent> get events => _events;

  Future<void> close() => _close();
}

SSEStream parseSSEStream(Stream<List<int>> bytes) {
  final controller = StreamController<SSEEvent>();
  var buffer = "";
  final dataLines = <String>[];
  var eventName = "";
  var eventId = "";
  int? retry;
  var hasField = false;

  void dispatch() {
    if (!hasField) return;
    if (!controller.isClosed) {
      controller.add(
        SSEEvent(
          id: eventId,
          event: eventName.isEmpty ? "message" : eventName,
          data: dataLines.join("\n"),
          retry: retry,
        ),
      );
    }
    dataLines.clear();
    eventName = "";
    eventId = "";
    retry = null;
    hasField = false;
  }

  void parseLine(String raw) {
    final line = raw.endsWith("\r") ? raw.substring(0, raw.length - 1) : raw;
    if (line.isEmpty) {
      dispatch();
      return;
    }
    if (line.startsWith(":")) return;

    var field = line;
    var value = "";
    final idx = line.indexOf(":");
    if (idx >= 0) {
      field = line.substring(0, idx);
      value = line.substring(idx + 1);
      if (value.startsWith(" ")) {
        value = value.substring(1);
      }
    }

    switch (field) {
      case "data":
        dataLines.add(value);
        hasField = true;
        break;
      case "event":
        eventName = value;
        hasField = true;
        break;
      case "id":
        eventId = value;
        hasField = true;
        break;
      case "retry":
        final ms = int.tryParse(value);
        if (ms != null && ms >= 0) {
          retry = ms;
          hasField = true;
        }
        break;
    }
  }

  void parseBuffer(bool finalChunk) {
    while (true) {
      final idx = buffer.indexOf("\n");
      if (idx < 0) break;
      final line = buffer.substring(0, idx);
      buffer = buffer.substring(idx + 1);
      parseLine(line);
    }
    if (finalChunk) {
      if (buffer.isNotEmpty) {
        parseLine(buffer);
        buffer = "";
      }
      dispatch();
    }
  }

  late final StreamSubscription<String> subscription;
  subscription = utf8.decoder.bind(bytes).listen(
    (chunk) {
      buffer += chunk;
      parseBuffer(false);
    },
    onError: (Object error, StackTrace stackTrace) {
      if (!controller.isClosed) {
        controller.addError(error, stackTrace);
      }
    },
    onDone: () async {
      parseBuffer(true);
      if (!controller.isClosed) {
        await controller.close();
      }
    },
    cancelOnError: true,
  );

  return SSEStream(controller.stream, () async {
    await subscription.cancel();
    if (!controller.isClosed) {
      await controller.close();
    }
  });
}

String createUrl(String baseUrl, String path) {
  return baseUrl + path;
}

class BaseApiClient {
  BaseApiClient({this.baseUrl = ""}) {
    _dio = Dio(
      BaseOptions(
        baseUrl: baseUrl,
        validateStatus: (status) {
          return true;
        },
      ),
    );

    headers = <String, String>{};
  }

  String baseUrl;
  late Dio _dio;
  late Map<String, String> headers;

  AsyncResultDart<Map<String, dynamic>, ApiError> request(
    String method,
    String path, {
    RequestOptions? options,
    Map<String, dynamic>? body,
  }) async {
    final headers = <String, dynamic>{...this.headers};
    headers["Content-Type"] = "application/json";

    if (options?.headers != null) {
      headers.addAll(options!.headers!);
    }

    final res = await _dio.request(
      path,
      options: Options(method: method, headers: headers),
      queryParameters: options?.query,
      data: body != null ? jsonEncode(body) : null,
    );

    final data = res.data as Map<String, dynamic>;

    final success = data["success"] as bool;

    if (!success) {
      final error = data["error"] as Map<String, dynamic>;
      return Failure(
        ApiError(
          error["type"] as String,
          error["code"] as int,
          error["message"] as String,
          extra: error["extra"],
        ),
      );
    }

    return Success(data["data"]);
  }

  AsyncResultDart<RawResponse, ApiError> requestRaw(
    String method,
    String path, {
    RequestOptions? options,
  }) async {
    final headers = <String, dynamic>{...this.headers};

    if (options?.headers != null) {
      headers.addAll(options!.headers!);
    }

    final res = await _dio.request<ResponseBody>(
      path,
      options: Options(
        method: method,
        headers: headers,
        responseType: ResponseType.stream,
      ),
      queryParameters: options?.query,
    );

    final statusCode = res.statusCode ?? 0;

    if (statusCode < 200 || statusCode >= 300) {
      final body = res.data;
      if (body != null) {
        try {
          final bytes = await body.stream.fold<List<int>>(
            <int>[],
            (buffer, chunk) => buffer..addAll(chunk),
          );
          final decoded =
              jsonDecode(utf8.decode(bytes)) as Map<String, dynamic>;
          if (decoded["success"] == false &&
              decoded["error"] is Map<String, dynamic>) {
            final error = decoded["error"] as Map<String, dynamic>;
            return Failure(
              ApiError(
                error["type"] as String,
                error["code"] as int,
                error["message"] as String,
                extra: error["extra"],
              ),
            );
          }
        } catch (_) {
          // Fall through to generic status error.
        }
      }
      return Failure(
        ApiError(
          "HTTP_ERROR",
          statusCode,
          "unexpected response status: $statusCode",
        ),
      );
    }

    return Success(
      RawResponse(
        statusCode: statusCode,
        headers: res.headers.map,
        contentType: res.headers.value("content-type"),
        body: res.data,
      ),
    );
  }

  AsyncResultDart<SSEStream, ApiError> requestSSE(
    String method,
    String path, {
    RequestOptions? options,
  }) async {
    final headers = <String, dynamic>{...this.headers};
    headers["Accept"] = "text/event-stream";

    if (options?.headers != null) {
      headers.addAll(options!.headers!);
    }

    final res = await _dio.request<ResponseBody>(
      path,
      options: Options(
        method: method,
        headers: headers,
        responseType: ResponseType.stream,
      ),
      queryParameters: options?.query,
    );

    final statusCode = res.statusCode ?? 0;
    final body = res.data;

    if (statusCode < 200 || statusCode >= 300) {
      if (body != null) {
        try {
          final bytes = await body.stream.fold<List<int>>(
            <int>[],
            (buffer, chunk) => buffer..addAll(chunk),
          );
          final decoded =
              jsonDecode(utf8.decode(bytes)) as Map<String, dynamic>;
          if (decoded["success"] == false &&
              decoded["error"] is Map<String, dynamic>) {
            final error = decoded["error"] as Map<String, dynamic>;
            return Failure(
              ApiError(
                error["type"] as String,
                error["code"] as int,
                error["message"] as String,
                extra: error["extra"],
              ),
            );
          }
        } catch (_) {
          // Fall through to generic status error.
        }
      }
      return Failure(
        ApiError(
          "HTTP_ERROR",
          statusCode,
          "unexpected response status: $statusCode",
        ),
      );
    }

    if (body == null) {
      return Failure(
        const ApiError("STREAM_ERROR", 0, "missing response body"),
      );
    }

    return Success(parseSSEStream(body.stream));
  }

  AsyncResultDart<Map<String, dynamic>, ApiError> requestForm(
    String method,
    String path, {
    RequestOptions? options,
    FormData? body,
  }) async {
    final headers = <String, dynamic>{...this.headers};

    if (options?.headers != null) {
      headers.addAll(options!.headers!);
    }

    final res = await _dio.request(
      path,
      options: Options(method: method, headers: headers),
      queryParameters: options?.query,
      data: body,
    );

    final data = res.data as Map<String, dynamic>;

    final success = data["success"] as bool;

    if (!success) {
      final error = data["error"] as Map<String, dynamic>;
      return Failure(
        ApiError(
          error["type"] as String,
          error["code"] as int,
          error["message"] as String,
          extra: error["extra"],
        ),
      );
    }

    return Success(data["data"]);
  }
}
