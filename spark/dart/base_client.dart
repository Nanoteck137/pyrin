import 'dart:convert';

import 'package:result_dart/result_dart.dart';
import 'package:dio/dio.dart';

typedef FormDataType = FormData;

class ApiError {
  const ApiError(this.type, this.code, this.message);

  final String type;
  final int code;
  final String message;

  bool isType(String errorType) => type == errorType;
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
        ),
      );
    }

    return Success(data["data"]);
  }
}
