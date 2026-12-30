import 'package:dio/dio.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import '../config/app_config.dart';

class ApiClient {
  static const _accessKey = 'along_access_token';
  static const _refreshKey = 'along_refresh_token';
  static const _userKey = 'along_user_id';

  final FlutterSecureStorage storage;
  final void Function()? onSessionExpired;
  late final Dio dio;
  bool _refreshing = false;

  ApiClient({FlutterSecureStorage? storage, this.onSessionExpired})
      : storage = storage ?? const FlutterSecureStorage() {
    dio = Dio(BaseOptions(
      baseUrl: AppConfig.apiBase,
      connectTimeout: const Duration(seconds: 10),
      receiveTimeout: const Duration(seconds: 15),
      headers: {
        'Content-Type': 'application/json',
        'ngrok-skip-browser-warning': 'true',
      },
    ));

    dio.interceptors.add(InterceptorsWrapper(
      onRequest: (options, handler) async {
        if (!options.path.startsWith('/auth/')) {
          final token = await this.storage.read(key: _accessKey);
          if (token != null && token.isNotEmpty) {
            options.headers['Authorization'] = 'Bearer $token';
          }
        }
        handler.next(options);
      },
      onError: (err, handler) async {
        final req = err.requestOptions;
        if (err.response?.statusCode == 401 &&
            !req.path.startsWith('/auth/') &&
            req.extra['retried'] != true) {
          final ok = await _tryRefresh();
          if (ok) {
            final token = await this.storage.read(key: _accessKey);
            req.headers['Authorization'] = 'Bearer $token';
            req.extra['retried'] = true;
            try {
              final retry = await dio.fetch(req);
              return handler.resolve(retry);
            } catch (_) {}
          } else {
            await clearSession();
            onSessionExpired?.call();
          }
        }
        handler.next(err);
      },
    ));
  }

  Future<bool> checkHealth() async {
    try {
      final res = await Dio(BaseOptions(
        connectTimeout: const Duration(seconds: 5),
        receiveTimeout: const Duration(seconds: 5),
        headers: {'ngrok-skip-browser-warning': 'true'},
      )).get('${AppConfig.apiRoot.replaceAll(RegExp(r'/+$'), '')}/health');
      return res.statusCode == 200 && res.data is Map && res.data['status'] == 'ok';
    } catch (_) {
      return false;
    }
  }

  Future<void> saveSession({
    String? userId,
    required String accessToken,
    required String refreshToken,
  }) async {
    await storage.write(key: _accessKey, value: accessToken);
    await storage.write(key: _refreshKey, value: refreshToken);
    if (userId != null) {
      await storage.write(key: _userKey, value: userId);
    }
  }

  Future<String?> getAccessToken() => storage.read(key: _accessKey);
  Future<String?> getRefreshToken() => storage.read(key: _refreshKey);
  Future<String?> getUserId() => storage.read(key: _userKey);

  Future<void> clearSession() async {
    await storage.delete(key: _accessKey);
    await storage.delete(key: _refreshKey);
    await storage.delete(key: _userKey);
  }

  Future<bool> _tryRefresh() async {
    if (_refreshing) return false;
    final refresh = await storage.read(key: _refreshKey);
    if (refresh == null || refresh.isEmpty) return false;
    _refreshing = true;
    try {
      final res = await Dio(BaseOptions(
        baseUrl: AppConfig.apiBase,
        headers: {'ngrok-skip-browser-warning': 'true'},
      )).post('/auth/refresh', data: {'refresh_token': refresh});
      await saveSession(
        accessToken: res.data['access_token'] as String,
        refreshToken: res.data['refresh_token'] as String,
      );
      return true;
    } catch (_) {
      return false;
    } finally {
      _refreshing = false;
    }
  }

  static String extractError(Object err) {
    if (err is DioException) {
      final data = err.response?.data;
      if (data is Map && data['error'] != null) {
        return data['error'].toString();
      }
      if (err.type == DioExceptionType.connectionError ||
          err.type == DioExceptionType.connectionTimeout) {
        return 'Cannot reach the API server. Make sure ngrok and the Go backend are running.';
      }
      return err.message ?? 'Request failed';
    }
    return err.toString();
  }
}

