import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../core/api/api_client.dart';
import '../../core/utils/places.dart';
import '../../shared/models.dart';
import '../auth/auth_provider.dart';
import '../messaging/chat_screen.dart';

class JourneysScreen extends ConsumerStatefulWidget {
  const JourneysScreen({super.key});

  @override
  ConsumerState<JourneysScreen> createState() => _JourneysScreenState();
}

class _JourneysScreenState extends ConsumerState<JourneysScreen> {
  List<MyJourney> _mine = [];
  List<Map<String, dynamic>> _received = [];
  List<Map<String, dynamic>> _sent = [];
  bool _loading = true;
  String? _error;

  @override
  void initState() {
    super.initState();
    _loadAll();
  }

  Future<void> _loadAll() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final dio = ref.read(apiClientProvider).dio;
      final results = await Future.wait([
        dio.get('/journeys/mine'),
        dio.get('/requests/received'),
        dio.get('/requests/sent'),
      ]);
      setState(() {
        _mine = (results[0].data as List)
            .map((e) => MyJourney.fromJson(e as Map<String, dynamic>))
            .toList();
        _received = (results[1].data as List).cast<Map<String, dynamic>>();
        _sent = (results[2].data as List).cast<Map<String, dynamic>>();
      });
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _act(String method, String path, String successMsg, {Map<String, dynamic>? data}) async {
    try {
      final dio = ref.read(apiClientProvider).dio;
      if (method == 'DELETE') {
        await dio.delete(path, data: data);
      } else {
        await dio.post(path, data: data);
      }
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text(successMsg)));
      }
      await _loadAll();
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    }
  }

  @override
  Widget build(BuildContext context) {
    ref.listen<int>(refreshTickProvider, (_, __) => _loadAll());

    return DefaultTabController(
      length: 3,
      child: Column(
        children: [
          Container(
            color: Colors.white,
            child: TabBar(
              tabs: [
                Tab(text: 'My rides (${_mine.length})'),
                Tab(text: 'Incoming (${_received.length})'),
                Tab(text: 'Sent (${_sent.length})'),
              ],
            ),
          ),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.all(10),
              child: Text(_error!, style: const TextStyle(color: Colors.redAccent, fontSize: 12)),
            ),
          Expanded(
            child: _loading
                ? const Center(child: CircularProgressIndicator())
                : TabBarView(
                    children: [
                      _buildMine(),
                      _buildReceived(),
                      _buildSent(),
                    ],
                  ),
          ),
        ],
      ),
    );
  }

  Widget _buildMine() {
    if (_mine.isEmpty) {
      return const Center(child: Text('No journeys yet.'));
    }
    return RefreshIndicator(
      onRefresh: _loadAll,
      child: ListView.builder(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 96),
        itemCount: _mine.length,
        itemBuilder: (_, i) {
          final j = _mine[i];
          final activeDriver =
              j.role == 'driver' && j.status != 'completed' && j.status != 'cancelled';
          return Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: Card(
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        Expanded(
                          child: Text(
                            '${j.originName} → ${j.destinationName}',
                            style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 15),
                          ),
                        ),
                        Chip(label: Text(j.status), visualDensity: VisualDensity.compact),
                      ],
                    ),
                    Text(
                      '${formatDateTime(j.departureAt)} · ${j.role}',
                      style: const TextStyle(fontSize: 12, color: Colors.black54),
                    ),
                    if (activeDriver) ...[
                      const SizedBox(height: 10),
                      Wrap(
                        spacing: 8,
                        children: [
                          if (j.status == 'open' || j.status == 'full')
                            OutlinedButton(
                              onPressed: () =>
                                  _act('POST', '/journeys/${j.id}/start', 'Journey started!'),
                              child: const Text('Start'),
                            ),
                          FilledButton(
                            onPressed: () =>
                                _act('POST', '/journeys/${j.id}/complete', 'Journey completed!'),
                            child: const Text('Complete'),
                          ),
                          TextButton(
                            onPressed: () => _act(
                              'DELETE',
                              '/journeys/${j.id}',
                              'Journey cancelled.',
                              data: {'reason': 'Cancelled by host'},
                            ),
                            child: const Text('Cancel', style: TextStyle(color: Colors.redAccent)),
                          ),
                        ],
                      ),
                    ],
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  Widget _buildReceived() {
    if (_received.isEmpty) {
      return const Center(child: Text('No incoming requests yet.'));
    }
    return RefreshIndicator(
      onRefresh: _loadAll,
      child: ListView.builder(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 96),
        itemCount: _received.length,
        itemBuilder: (_, i) {
          final r = _received[i];
          final status = r['status'] as String;
          return Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: Card(
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        Text(r['passenger_name'] as String,
                            style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 15)),
                        Chip(label: Text(status), visualDensity: VisualDensity.compact),
                      ],
                    ),
                    Text(
                      '${r['pickup_name']} → ${r['dropoff_name']} · ${r['seats_requested']} seat(s)',
                      style: const TextStyle(fontSize: 12, color: Colors.black54),
                    ),
                    if ((r['intro_message'] ?? '').toString().isNotEmpty) ...[
                      const SizedBox(height: 6),
                      Text('“${r['intro_message']}”', style: const TextStyle(fontSize: 13)),
                    ],
                    const SizedBox(height: 10),
                    Wrap(
                      spacing: 8,
                      children: [
                        if (status == 'pending') ...[
                          FilledButton(
                            onPressed: () =>
                                _act('POST', '/requests/${r['id']}/accept', 'Seat reserved!'),
                            child: const Text('Accept'),
                          ),
                          OutlinedButton(
                            onPressed: () =>
                                _act('POST', '/requests/${r['id']}/reject', 'Request declined.'),
                            child: const Text('Reject'),
                          ),
                        ],
                        OutlinedButton.icon(
                          onPressed: () => Navigator.push(
                            context,
                            MaterialPageRoute(
                              builder: (_) => ChatScreen(
                                requestId: r['id'] as String,
                                title: r['passenger_name'] as String,
                                status: status,
                                otherUserId: r['passenger_id'] as String,
                              ),
                            ),
                          ),
                          icon: const Icon(Icons.chat_bubble_outline, size: 16),
                          label: const Text('Chat'),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }

  Widget _buildSent() {
    if (_sent.isEmpty) {
      return const Center(child: Text('No sent requests yet.'));
    }
    return RefreshIndicator(
      onRefresh: _loadAll,
      child: ListView.builder(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 96),
        itemCount: _sent.length,
        itemBuilder: (_, i) {
          final r = _sent[i];
          final status = r['status'] as String;
          return Padding(
            padding: const EdgeInsets.only(bottom: 10),
            child: Card(
              child: Padding(
                padding: const EdgeInsets.all(14),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      mainAxisAlignment: MainAxisAlignment.spaceBetween,
                      children: [
                        Expanded(
                          child: Text(
                            '${r['origin_name']} → ${r['destination_name']}',
                            style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 15),
                          ),
                        ),
                        Chip(label: Text(status), visualDensity: VisualDensity.compact),
                      ],
                    ),
                    Text(
                      '${formatDateTime(r['departure_at'] as String)} · ${r['seats_requested']} seat(s)',
                      style: const TextStyle(fontSize: 12, color: Colors.black54),
                    ),
                    const SizedBox(height: 10),
                    Wrap(
                      spacing: 8,
                      children: [
                        OutlinedButton.icon(
                          onPressed: () => Navigator.push(
                            context,
                            MaterialPageRoute(
                              builder: (_) => ChatScreen(
                                requestId: r['id'] as String,
                                title: '${r['origin_name']} → ${r['destination_name']}',
                                status: status,
                              ),
                            ),
                          ),
                          icon: const Icon(Icons.chat_bubble_outline, size: 16),
                          label: const Text('Chat'),
                        ),
                        if (status == 'pending' || status == 'accepted')
                          TextButton(
                            onPressed: () =>
                                _act('POST', '/requests/${r['id']}/cancel', 'Request cancelled.'),
                            child: const Text('Cancel', style: TextStyle(color: Colors.redAccent)),
                          ),
                      ],
                    ),
                  ],
                ),
              ),
            ),
          );
        },
      ),
    );
  }
}

