import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../core/api/api_client.dart';
import '../../core/theme/app_theme.dart';
import '../../core/utils/places.dart';
import '../auth/auth_provider.dart';

class ChatScreen extends ConsumerStatefulWidget {
  final String requestId;
  final String title;
  final String status;
  final String? otherUserId;

  const ChatScreen({
    super.key,
    required this.requestId,
    required this.title,
    required this.status,
    this.otherUserId,
  });

  @override
  ConsumerState<ChatScreen> createState() => _ChatScreenState();
}

class _ChatScreenState extends ConsumerState<ChatScreen> {
  final _msgCtrl = TextEditingController();
  List<Map<String, dynamic>> _messages = [];
  String? _error;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _msgCtrl.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final res = await ref.read(apiClientProvider).dio.get('/requests/${widget.requestId}/messages');
      setState(() {
        _messages = (res.data as List).cast<Map<String, dynamic>>();
        _error = null;
      });
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    }
  }

  Future<void> _send() async {
    final text = _msgCtrl.text.trim();
    if (text.isEmpty) return;
    setState(() => _busy = true);
    try {
      await ref.read(apiClientProvider).dio.post(
        '/requests/${widget.requestId}/messages',
        data: {'body': text},
      );
      _msgCtrl.clear();
      await _load();
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _blockUser() async {
    if (widget.otherUserId == null) return;
    try {
      await ref.read(apiClientProvider).dio.post(
        '/safety/block',
        data: {'blocked_id': widget.otherUserId},
      );
      if (mounted) {
        Navigator.pop(context);
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('User blocked. Messaging closed.')),
        );
      }
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    }
  }

  @override
  Widget build(BuildContext context) {
    final me = ref.watch(authProvider).userId;
    final closed = widget.status != 'pending' && widget.status != 'accepted';

    return Scaffold(
      appBar: AppBar(
        title: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(widget.title, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600)),
            Text(
              widget.status == 'pending'
                  ? 'Limited pre-acceptance chat'
                  : closed
                      ? 'Closed (${widget.status})'
                      : 'Journey chat',
              style: const TextStyle(fontSize: 11, color: Colors.black54),
            ),
          ],
        ),
        actions: [
          if (widget.otherUserId != null)
            IconButton(
              icon: const Icon(Icons.block, color: Colors.redAccent),
              tooltip: 'Block user',
              onPressed: _blockUser,
            ),
        ],
      ),
      body: Column(
        children: [
          if (_error != null)
            Container(
              width: double.infinity,
              color: const Color(0xFFFFE4E6),
              padding: const EdgeInsets.all(10),
              child: Text(_error!, style: const TextStyle(color: Color(0xFFBE123C), fontSize: 12)),
            ),
          Expanded(
            child: _messages.isEmpty
                ? const Center(
                    child: Text(
                      'No messages yet. Discuss pickup spots or timing.',
                      style: TextStyle(color: Colors.black45, fontSize: 13),
                    ),
                  )
                : ListView.builder(
                    padding: const EdgeInsets.all(14),
                    itemCount: _messages.length,
                    itemBuilder: (_, i) {
                      final m = _messages[i];
                      final mine = m['sender_id'] == me;
                      return Align(
                        alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
                        child: Container(
                          margin: const EdgeInsets.only(bottom: 8),
                          padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
                          constraints: const BoxConstraints(maxWidth: 280),
                          decoration: BoxDecoration(
                            color: mine ? AppTheme.primary : Colors.white,
                            borderRadius: BorderRadius.circular(16),
                            border: mine ? null : Border.all(color: const Color(0xFFE2E8F0)),
                          ),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Text(
                                m['body'] as String,
                                style: TextStyle(
                                  color: mine ? Colors.white : Colors.black87,
                                  fontSize: 14,
                                ),
                              ),
                              const SizedBox(height: 4),
                              Text(
                                '${formatDateTime(m['created_at'] as String)}${mine && m['read_at'] != null ? ' · Read' : ''}',
                                style: TextStyle(
                                  fontSize: 10,
                                  color: mine ? Colors.white70 : Colors.black45,
                                ),
                              ),
                            ],
                          ),
                        ),
                      );
                    },
                  ),
          ),
          if (!closed)
            SafeArea(
              child: Padding(
                padding: const EdgeInsets.all(10),
                child: Row(
                  children: [
                    Expanded(
                      child: TextField(
                        controller: _msgCtrl,
                        decoration: const InputDecoration(hintText: 'Journey-related message…'),
                      ),
                    ),
                    const SizedBox(width: 8),
                    IconButton.filled(
                      onPressed: _busy ? null : _send,
                      icon: const Icon(Icons.send),
                    ),
                  ],
                ),
              ),
            ),
        ],
      ),
    );
  }
}

