import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../core/api/api_client.dart';
import '../../core/config/app_config.dart';
import '../../core/theme/app_theme.dart';
import 'auth_provider.dart';

class AuthScreen extends ConsumerStatefulWidget {
  const AuthScreen({super.key});

  @override
  ConsumerState<AuthScreen> createState() => _AuthScreenState();
}

enum _AuthMode { login, register, verify }

class _AuthScreenState extends ConsumerState<AuthScreen> {
  _AuthMode _mode = _AuthMode.login;
  bool _busy = false;
  String? _error;
  String? _notice;
  String? _pendingUserId;

  final _identifierCtrl = TextEditingController();
  final _passwordCtrl = TextEditingController();
  final _nameCtrl = TextEditingController();
  final _emailCtrl = TextEditingController();
  final _phoneCtrl = TextEditingController();
  final _dobCtrl = TextEditingController();
  final _regPassCtrl = TextEditingController();
  final _otpCtrl = TextEditingController();

  @override
  void dispose() {
    _identifierCtrl.dispose();
    _passwordCtrl.dispose();
    _nameCtrl.dispose();
    _emailCtrl.dispose();
    _phoneCtrl.dispose();
    _dobCtrl.dispose();
    _regPassCtrl.dispose();
    _otpCtrl.dispose();
    super.dispose();
  }

  Future<void> _submitLogin() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref.read(authProvider.notifier).login(_identifierCtrl.text, _passwordCtrl.text);
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _submitRegister() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final uid = await ref.read(authProvider.notifier).register(
            fullName: _nameCtrl.text,
            email: _emailCtrl.text,
            phone: _phoneCtrl.text,
            password: _regPassCtrl.text,
            dob: _dobCtrl.text,
          );
      setState(() {
        _pendingUserId = uid;
        _notice = 'Account created. Enter the 6-digit OTP logged by the server.';
        _mode = _AuthMode.verify;
      });
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _submitOtp() async {
    if (_pendingUserId == null) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref.read(authProvider.notifier).verifyOtp(_pendingUserId!, _otpCtrl.text);
      setState(() {
        _notice = 'Verified! You can now sign in.';
        _identifierCtrl.text =
            _emailCtrl.text.trim().isNotEmpty ? _emailCtrl.text.trim() : _phoneCtrl.text.trim();
        _passwordCtrl.text = _regPassCtrl.text;
        _mode = _AuthMode.login;
      });
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final auth = ref.watch(authProvider);

    return Scaffold(
      body: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(20),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Center(
                    child: Container(
                      width: 52,
                      height: 52,
                      decoration: BoxDecoration(
                        color: AppTheme.primary,
                        borderRadius: BorderRadius.circular(16),
                      ),
                      child: const Icon(Icons.explore, color: Colors.white, size: 28),
                    ),
                  ),
                  const SizedBox(height: 12),
                  const Text(
                    'Along',
                    textAlign: TextAlign.center,
                    style: TextStyle(fontSize: 24, fontWeight: FontWeight.w700),
                  ),
                  const SizedBox(height: 4),
                  const Text(
                    'Travel your way. Meet people going your way.',
                    textAlign: TextAlign.center,
                    style: TextStyle(fontSize: 13, color: Colors.black54),
                  ),
                  const SizedBox(height: 16),
                  // API Status Chip
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
                      child: Row(
                        children: [
                          Container(
                            width: 8,
                            height: 8,
                            decoration: BoxDecoration(
                              shape: BoxShape.circle,
                              color: auth.apiOnline ? Colors.green : Colors.redAccent,
                            ),
                          ),
                          const SizedBox(width: 8),
                          Expanded(
                            child: Text(
                              'API ${auth.apiOnline ? "Online" : "Offline"} · ${AppConfig.apiRoot.replaceFirst(RegExp(r'^https?://'), '')}',
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(fontSize: 11, color: Colors.black54),
                            ),
                          ),
                          IconButton(
                            icon: const Icon(Icons.refresh, size: 18),
                            onPressed: () => ref.read(authProvider.notifier).checkHealth(),
                            visualDensity: VisualDensity.compact,
                          ),
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(height: 14),
                  Card(
                    child: Padding(
                      padding: const EdgeInsets.all(18),
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          if (_mode != _AuthMode.verify) ...[
                            SegmentedButton<_AuthMode>(
                              segments: const [
                                ButtonSegment(value: _AuthMode.login, label: Text('Sign in')),
                                ButtonSegment(value: _AuthMode.register, label: Text('Register')),
                              ],
                              selected: {_mode},
                              onSelectionChanged: (s) => setState(() {
                                _mode = s.first;
                                _error = null;
                              }),
                            ),
                            const SizedBox(height: 16),
                          ],
                          if (_notice != null)
                            Container(
                              margin: const EdgeInsets.only(bottom: 12),
                              padding: const EdgeInsets.all(10),
                              decoration: BoxDecoration(
                                color: const Color(0xFFCCFBF1),
                                borderRadius: BorderRadius.circular(10),
                              ),
                              child: Text(_notice!, style: const TextStyle(fontSize: 12)),
                            ),
                          if (_error != null)
                            Container(
                              margin: const EdgeInsets.only(bottom: 12),
                              padding: const EdgeInsets.all(10),
                              decoration: BoxDecoration(
                                color: const Color(0xFFFFE4E6),
                                borderRadius: BorderRadius.circular(10),
                              ),
                              child: Text(
                                _error!,
                                style: const TextStyle(fontSize: 12, color: Color(0xFFBE123C)),
                              ),
                            ),
                          if (_mode == _AuthMode.login) ...[
                            TextField(
                              controller: _identifierCtrl,
                              decoration: const InputDecoration(labelText: 'Email or phone'),
                            ),
                            const SizedBox(height: 12),
                            TextField(
                              controller: _passwordCtrl,
                              obscureText: true,
                              decoration: const InputDecoration(labelText: 'Password'),
                            ),
                            const SizedBox(height: 16),
                            FilledButton(
                              onPressed: _busy ? null : _submitLogin,
                              child: Text(_busy ? 'Signing in…' : 'Sign in'),
                            ),
                          ] else if (_mode == _AuthMode.register) ...[
                            TextField(
                              controller: _nameCtrl,
                              decoration: const InputDecoration(labelText: 'Full name'),
                            ),
                            const SizedBox(height: 10),
                            TextField(
                              controller: _emailCtrl,
                              keyboardType: TextInputType.emailAddress,
                              decoration: const InputDecoration(labelText: 'Email'),
                            ),
                            const SizedBox(height: 10),
                            TextField(
                              controller: _phoneCtrl,
                              keyboardType: TextInputType.phone,
                              decoration: const InputDecoration(labelText: 'Phone (+91...)'),
                            ),
                            const SizedBox(height: 10),
                            TextField(
                              controller: _dobCtrl,
                              decoration: const InputDecoration(
                                  labelText: 'Date of birth (YYYY-MM-DD)'),
                            ),
                            const SizedBox(height: 10),
                            TextField(
                              controller: _regPassCtrl,
                              obscureText: true,
                              decoration: const InputDecoration(labelText: 'Password (8+ chars)'),
                            ),
                            const SizedBox(height: 16),
                            FilledButton(
                              onPressed: _busy ? null : _submitRegister,
                              child: Text(_busy ? 'Creating…' : 'Create account'),
                            ),
                          ] else ...[
                            const Text(
                              'Verify OTP',
                              style: TextStyle(fontSize: 16, fontWeight: FontWeight.w600),
                            ),
                            const SizedBox(height: 10),
                            TextField(
                              controller: _otpCtrl,
                              keyboardType: TextInputType.number,
                              maxLength: 6,
                              decoration: const InputDecoration(labelText: '6-digit code'),
                            ),
                            const SizedBox(height: 12),
                            FilledButton(
                              onPressed: _busy ? null : _submitOtp,
                              child: Text(_busy ? 'Verifying…' : 'Verify OTP'),
                            ),
                            TextButton(
                              onPressed: () => setState(() => _mode = _AuthMode.login),
                              child: const Text('Skip to sign in'),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

