import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../core/api/api_client.dart';
import '../../core/utils/places.dart';
import '../../shared/models.dart';
import '../auth/auth_provider.dart';

class ExploreScreen extends ConsumerStatefulWidget {
  const ExploreScreen({super.key});

  @override
  ConsumerState<ExploreScreen> createState() => _ExploreScreenState();
}

class _ExploreScreenState extends ConsumerState<ExploreScreen> {
  String _origin = '';
  String _destination = '';
  String _vehicleType = '';
  int _seats = 1;

  bool _loading = false;
  String? _error;
  List<JourneyBrowseItem> _browse = [];
  List<JourneyMatchItem>? _matches;

  @override
  void initState() {
    super.initState();
    _loadBrowse();
  }

  Future<void> _loadBrowse() async {
    setState(() {
      _loading = true;
      _error = null;
      _matches = null;
    });
    try {
      final res = await ref.read(apiClientProvider).dio.get('/journeys');
      final list = (res.data as List)
          .map((e) => JourneyBrowseItem.fromJson(e as Map<String, dynamic>))
          .toList();
      setState(() => _browse = list);
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<void> _runMatch() async {
    if (_origin.isEmpty || _destination.isEmpty) {
      return _loadBrowse();
    }
    final o = findPlace(_origin);
    final d = findPlace(_destination);
    if (o == null || d == null) return;

    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final res = await ref.read(apiClientProvider).dio.get('/journeys', queryParameters: {
        'origin_lat': o.lat,
        'origin_lng': o.lng,
        'dest_lat': d.lat,
        'dest_lng': d.lng,
        'seats': _seats,
        if (_vehicleType.isNotEmpty) 'vehicle_type': _vehicleType,
      });
      final list = (res.data as List)
          .map((e) => JourneyMatchItem.fromJson(e as Map<String, dynamic>))
          .toList();
      setState(() => _matches = list);
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  void _openDetail(String journeyId) {
    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (_) => _JourneyDetailSheet(journeyId: journeyId),
    );
  }

  @override
  Widget build(BuildContext context) {
    ref.listen<int>(refreshTickProvider, (_, __) => _loadBrowse());

    return RefreshIndicator(
      onRefresh: _loadBrowse,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 96),
        children: [
          Card(
            child: Padding(
              padding: const EdgeInsets.all(14),
              child: Column(
                children: [
                  DropdownButtonFormField<String>(
                    value: _origin,
                    decoration: const InputDecoration(labelText: 'From'),
                    items: [
                      const DropdownMenuItem(value: '', child: Text('Any starting place')),
                      ...presetPlaces
                          .map((p) => DropdownMenuItem(value: p.name, child: Text(p.name))),
                    ],
                    onChanged: (v) => setState(() => _origin = v ?? ''),
                  ),
                  const SizedBox(height: 10),
                  DropdownButtonFormField<String>(
                    value: _destination,
                    decoration: const InputDecoration(labelText: 'Going to'),
                    items: [
                      const DropdownMenuItem(value: '', child: Text('Any destination')),
                      ...presetPlaces
                          .map((p) => DropdownMenuItem(value: p.name, child: Text(p.name))),
                    ],
                    onChanged: (v) => setState(() => _destination = v ?? ''),
                  ),
                  const SizedBox(height: 10),
                  Row(
                    children: [
                      Expanded(
                        child: DropdownButtonFormField<String>(
                          value: _vehicleType,
                          decoration: const InputDecoration(labelText: 'Vehicle'),
                          items: const [
                            DropdownMenuItem(value: '', child: Text('All')),
                            DropdownMenuItem(value: 'car', child: Text('Car')),
                            DropdownMenuItem(value: 'motorcycle', child: Text('Bike')),
                            DropdownMenuItem(value: 'scooter', child: Text('Scooter')),
                          ],
                          onChanged: (v) => setState(() => _vehicleType = v ?? ''),
                        ),
                      ),
                      const SizedBox(width: 10),
                      SizedBox(
                        width: 90,
                        child: DropdownButtonFormField<int>(
                          value: _seats,
                          decoration: const InputDecoration(labelText: 'Seats'),
                          items: [1, 2, 3, 4]
                              .map((n) => DropdownMenuItem(value: n, child: Text('$n')))
                              .toList(),
                          onChanged: (v) => setState(() => _seats = v ?? 1),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 12),
                  Row(
                    children: [
                      Expanded(
                        child: FilledButton.icon(
                          onPressed: _runMatch,
                          icon: const Icon(Icons.search, size: 18),
                          label: const Text('Find matching rides'),
                        ),
                      ),
                      if (_matches != null) ...[
                        const SizedBox(width: 8),
                        OutlinedButton(
                          onPressed: () {
                            setState(() {
                              _origin = '';
                              _destination = '';
                            });
                            _loadBrowse();
                          },
                          child: const Text('Reset'),
                        ),
                      ],
                    ],
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 16),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(bottom: 12),
              child: Text(_error!, style: const TextStyle(color: Colors.redAccent, fontSize: 13)),
            ),
          Text(
            _matches != null
                ? 'Matched routes (${_matches!.length})'
                : 'Open journeys (${_browse.length})',
            style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 15),
          ),
          const SizedBox(height: 10),
          if (_loading)
            const Padding(
              padding: EdgeInsets.all(32),
              child: Center(child: CircularProgressIndicator()),
            )
          else if (_matches != null)
            ..._matches!.isEmpty
                ? [
                    const Card(
                      child: Padding(
                        padding: EdgeInsets.all(24),
                        child: Text(
                          'No overlapping routes found yet.',
                          textAlign: TextAlign.center,
                        ),
                      ),
                    ),
                  ]
                : _matches!.map((m) => Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: Card(
                        child: InkWell(
                          borderRadius: BorderRadius.circular(16),
                          onTap: () => _openDetail(m.journeyId),
                          child: Padding(
                            padding: const EdgeInsets.all(14),
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              children: [
                                Row(
                                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                                  children: [
                                    Text(
                                      m.matchType == 'exact_destination'
                                          ? 'Exact destination'
                                          : '${m.overlapPct.toStringAsFixed(0)}% route overlap',
                                      style: const TextStyle(fontWeight: FontWeight.w600),
                                    ),
                                    Chip(
                                      label: Text('${m.score.toStringAsFixed(0)} match'),
                                      visualDensity: VisualDensity.compact,
                                    ),
                                  ],
                                ),
                                const SizedBox(height: 6),
                                Wrap(
                                  spacing: 6,
                                  runSpacing: 6,
                                  children: m.reasons
                                      .map((r) => Chip(
                                            label: Text(r, style: const TextStyle(fontSize: 11)),
                                            visualDensity: VisualDensity.compact,
                                          ))
                                      .toList(),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    ))
          else
            ..._browse.isEmpty
                ? [
                    const Card(
                      child: Padding(
                        padding: EdgeInsets.all(24),
                        child: Text(
                          'No open journeys yet. Tap Offer Ride to publish the first one.',
                          textAlign: TextAlign.center,
                        ),
                      ),
                    ),
                  ]
                : _browse.map((j) => Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: Card(
                        child: InkWell(
                          borderRadius: BorderRadius.circular(16),
                          onTap: () => _openDetail(j.journeyId),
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
                                        style: const TextStyle(
                                            fontSize: 15, fontWeight: FontWeight.w600),
                                      ),
                                    ),
                                    Chip(
                                      label: Text(
                                        preferenceLabel(j.preference),
                                        style: const TextStyle(fontSize: 11),
                                      ),
                                      visualDensity: VisualDensity.compact,
                                    ),
                                  ],
                                ),
                                Text(
                                  formatDateTime(j.departureAt),
                                  style: const TextStyle(fontSize: 12, color: Colors.black54),
                                ),
                                const SizedBox(height: 10),
                                Row(
                                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                                  children: [
                                    Text(
                                      '${vehicleLabel(j.vehicleType)} · ${j.availableSeats} seat(s) left',
                                      style: const TextStyle(fontSize: 12, color: Colors.black87),
                                    ),
                                    Row(
                                      children: [
                                        Text(j.ownerName,
                                            style: const TextStyle(
                                                fontSize: 12, fontWeight: FontWeight.w500)),
                                        const SizedBox(width: 4),
                                        const Icon(Icons.star, size: 14, color: Colors.amber),
                                        Text(
                                          j.ownerRating > 0
                                              ? j.ownerRating.toStringAsFixed(1)
                                              : 'New',
                                          style: const TextStyle(fontSize: 12),
                                        ),
                                      ],
                                    ),
                                  ],
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    )),
        ],
      ),
    );
  }
}

class _JourneyDetailSheet extends ConsumerStatefulWidget {
  final String journeyId;
  const _JourneyDetailSheet({required this.journeyId});

  @override
  ConsumerState<_JourneyDetailSheet> createState() => _JourneyDetailSheetState();
}

class _JourneyDetailSheetState extends ConsumerState<_JourneyDetailSheet> {
  Map<String, dynamic>? _detail;
  String? _error;
  bool _busy = false;
  int _seats = 1;
  String _pickup = 'Cherthala';
  String _dropoff = 'Kochi';
  final _introCtrl = TextEditingController();

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _introCtrl.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final res = await ref.read(apiClientProvider).dio.get('/journeys/${widget.journeyId}');
      final data = res.data as Map<String, dynamic>;
      setState(() {
        _detail = data;
        _pickup = (data['pickup_name'] ?? data['origin_name'] ?? 'Cherthala') as String;
        _dropoff = (data['destination_name'] ?? 'Kochi') as String;
      });
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    }
  }

  Future<void> _requestSeat() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    final p = findPlace(_pickup) ?? presetPlaces[1];
    final d = findPlace(_dropoff) ?? presetPlaces[4];
    try {
      await ref.read(apiClientProvider).dio.post(
        '/journeys/${widget.journeyId}/requests',
        data: {
          'seats_requested': _seats,
          'pickup_name': _pickup,
          'pickup_lat': p.lat,
          'pickup_lng': p.lng,
          'dropoff_name': _dropoff,
          'dropoff_lat': d.lat,
          'dropoff_lng': d.lng,
          'intro_message': _introCtrl.text.trim(),
        },
      );
      if (mounted) {
        Navigator.pop(context);
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Seat request sent! Track it in Journeys.')),
        );
      }
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final bottomInset = MediaQuery.of(context).viewInsets.bottom;
    return Padding(
      padding: EdgeInsets.fromLTRB(20, 0, 20, 20 + bottomInset),
      child: _detail == null
          ? SizedBox(
              height: 180,
              child: Center(
                child: _error != null
                    ? Text(_error!, style: const TextStyle(color: Colors.redAccent))
                    : const CircularProgressIndicator(),
              ),
            )
          : SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    '${_detail!['origin_name']} → ${_detail!['destination_name']}',
                    style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    '${formatDateTime(_detail!['departure_at'] as String)} · ${_detail!['owner_name']}',
                    style: const TextStyle(fontSize: 13, color: Colors.black54),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    '${_detail!['vehicle_brand']} ${_detail!['vehicle_model']} (${vehicleLabel(_detail!['vehicle_type'] as String)}) · ${_detail!['available_seats']} seat(s) left',
                    style: const TextStyle(fontSize: 13),
                  ),
                  if ((_detail!['description'] ?? '').toString().isNotEmpty) ...[
                    const SizedBox(height: 8),
                    Text(_detail!['description'].toString(),
                        style: const TextStyle(fontSize: 13, color: Colors.black87)),
                  ],
                  const Divider(height: 24),
                  if (_error != null)
                    Padding(
                      padding: const EdgeInsets.only(bottom: 10),
                      child: Text(_error!, style: const TextStyle(color: Colors.redAccent)),
                    ),
                  Row(
                    children: [
                      Expanded(
                        child: DropdownButtonFormField<String>(
                          value: findPlace(_pickup) != null ? _pickup : presetPlaces[1].name,
                          decoration: const InputDecoration(labelText: 'Pickup'),
                          items: presetPlaces
                              .map((p) => DropdownMenuItem(value: p.name, child: Text(p.name)))
                              .toList(),
                          onChanged: (v) => setState(() => _pickup = v ?? _pickup),
                        ),
                      ),
                      const SizedBox(width: 10),
                      Expanded(
                        child: DropdownButtonFormField<String>(
                          value: findPlace(_dropoff) != null ? _dropoff : presetPlaces[4].name,
                          decoration: const InputDecoration(labelText: 'Dropoff'),
                          items: presetPlaces
                              .map((p) => DropdownMenuItem(value: p.name, child: Text(p.name)))
                              .toList(),
                          onChanged: (v) => setState(() => _dropoff = v ?? _dropoff),
                        ),
                      ),
                    ],
                  ),
                  const SizedBox(height: 10),
                  DropdownButtonFormField<int>(
                    value: _seats,
                    decoration: const InputDecoration(labelText: 'Seats needed'),
                    items: List.generate(
                      ((_detail!['available_seats'] as num).toInt()).clamp(1, 8),
                      (i) => DropdownMenuItem(value: i + 1, child: Text('${i + 1}')),
                    ),
                    onChanged: (v) => setState(() => _seats = v ?? 1),
                  ),
                  const SizedBox(height: 10),
                  TextField(
                    controller: _introCtrl,
                    maxLines: 2,
                    decoration: const InputDecoration(labelText: 'Short intro (optional)'),
                  ),
                  const SizedBox(height: 14),
                  FilledButton(
                    onPressed: _busy ? null : _requestSeat,
                    child: Text(_busy ? 'Sending…' : 'Request seat'),
                  ),
                ],
              ),
            ),
    );
  }
}

