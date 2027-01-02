import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../core/api/api_client.dart';

class AuthState {
  final bool loading;
  final bool authenticated;
  final String? userId;
  final bool apiOnline;

  const AuthState({
    this.loading = true,
    this.authenticated = false,
    this.userId,
    this.apiOnline = false,
  });

  AuthState copyWith({
    bool? loading,
    bool? authenticated,
    String? userId,
    bool? apiOnline,
  }) =>
      AuthState(
        loading: loading ?? this.loading,
        authenticated: authenticated ?? this.authenticated,
        userId: userId ?? this.userId,
        apiOnline: apiOnline ?? this.apiOnline,
      );
}

final Provider<ApiClient> apiClientProvider = Provider<ApiClient>((ref) {
  return ApiClient();
});

final StateNotifierProvider<AuthNotifier, AuthState> authProvider =
    StateNotifierProvider<AuthNotifier, AuthState>((ref) {
  final client = ref.read(apiClientProvider);
  final notifier = AuthNotifier(client);
  client.onSessionExpired = notifier.forceLogout;
  return notifier;
});

final refreshTickProvider = StateProvider<int>((ref) => 0);

class AuthNotifier extends StateNotifier<AuthState> {
  final ApiClient _api;

  AuthNotifier(this._api) : super(const AuthState()) {
    _bootstrap();
  }

  Future<void> _bootstrap() async {
    final token = await _api.getAccessToken();
    final userId = await _api.getUserId();
    final online = await _api.checkHealth();
    state = AuthState(
      loading: false,
      authenticated: token != null && token.isNotEmpty,
      userId: userId,
      apiOnline: online,
    );
  }

  Future<void> checkHealth() async {
    final online = await _api.checkHealth();
    state = state.copyWith(apiOnline: online);
  }

  Future<void> login(String identifier, String password) async {
    final res = await _api.dio.post('/auth/login', data: {
      'identifier': identifier.trim(),
      'password': password,
    });
    final data = res.data as Map<String, dynamic>;
    final uid = data['user_id'] as String;
    await _api.saveSession(
      userId: uid,
      accessToken: data['access_token'] as String,
      refreshToken: data['refresh_token'] as String,
    );
    state = state.copyWith(authenticated: true, userId: uid, loading: false);
  }

  Future<String> register({
    required String fullName,
    required String email,
    required String phone,
    required String password,
    required String dob,
  }) async {
    final res = await _api.dio.post('/auth/register', data: {
      'full_name': fullName.trim(),
      'email': email.trim(),
      'phone': phone.trim(),
      'password': password,
      'dob': dob.trim(),
    });
    return (res.data as Map<String, dynamic>)['user_id'] as String;
  }

  Future<void> verifyOtp(String userId, String code) async {
    await _api.dio.post('/auth/verify-otp', data: {
      'user_id': userId,
      'code': code.trim(),
    });
  }

  Future<void> logout() async {
    final refresh = await _api.getRefreshToken();
    if (refresh != null && refresh.isNotEmpty) {
      try {
        await _api.dio.post('/auth/logout', data: {'refresh_token': refresh});
      } catch (_) {}
    }
    await _api.clearSession();
    state = AuthState(loading: false, authenticated: false, apiOnline: state.apiOnline);
  }

  void forceLogout() {
    state = AuthState(loading: false, authenticated: false, apiOnline: state.apiOnline);
  }
}

