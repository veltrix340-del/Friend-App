class AppConfig {
  /// Default backend URL (override at build time with:
  /// flutter build apk --dart-define=API_URL=https://your-domain.com)
  static const String apiRoot = String.fromEnvironment(
    'API_URL',
    defaultValue: 'https://nonhierarchical-nicky-verminous.ngrok-free.dev',
  );

  static String get apiBase => '${apiRoot.replaceAll(RegExp(r'/+$'), '')}/api/v1';
}

