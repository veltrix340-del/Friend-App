import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../core/api/api_client.dart';
import '../../core/utils/places.dart';
import '../../shared/models.dart';
import '../auth/auth_provider.dart';

class OfferRideSheet extends ConsumerStatefulWidget {
  const OfferRideSheet({super.key});

  @override
  ConsumerState<OfferRideSheet> createState() => _OfferRideSheetState();
}

class _OfferRideSheetState extends ConsumerState<OfferRideSheet> {
  List<Vehicle> _vehicles = [];
  String? _vehicleId;
  String _origin = 'Cherthala';
  String _destination = 'Kochi';
  final List<String> _stops = ['Aroor'];
  String _newStop = '';
  int _seats = 2;
  String _preference = 'both';
  DateTime _departure = DateTime.now().add(const Duration(hours: 3));
  final _descCtrl = TextEditingController();
  bool _loading = true;
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _loadVehicles();
  }

  @override
  void dispose() {
    _descCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadVehicles() async {
    try {
      final res = await ref.read(apiClientProvider).dio.get('/vehicles');
      final list = (res.data as List)
          .map((e) => Vehicle.fromJson(e as Map<String, dynamic>))
          .toList();
      setState(() {
        _vehicles = list;
        if (list.isNotEmpty) {
          _vehicleId = list.first.id;
          _seats = _seats.clamp(1, list.first.passengerSeats);
        }
        _loading = false;
      });
    } catch (e) {
      setState(() {
        _error = ApiClient.extractError(e);
        _loading = false;
      });
    }
  }

  Future<void> _pickDeparture() async {
    final date = await showDatePicker(
      context: context,
      firstDate: DateTime.now(),
      lastDate: DateTime.now().add(const Duration(days: 90)),
      initialDate: _departure,
    );
    if (date == null || !mounted) return;
    final time = await showTimePicker(
      context: context,
      initialTime: TimeOfDay.fromDateTime(_departure),
    );
    if (time == null) return;
    setState(() {
      _departure = DateTime(date.year, date.month, date.day, time.hour, time.minute);
    });
  }

  Future<void> _submit() async {
    if (_vehicleId == null) return;
    final orig = findPlace(_origin);
    final dest = findPlace(_destination);
    if (orig == null || dest == null) return;

    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref.read(apiClientProvider).dio.post('/journeys', data: {
        'vehicle_id': _vehicleId,
        'origin': orig.toJson(),
        'destination': dest.toJson(),
        'pickup': orig.toJson(),
        'stops': _stops
            .map((s) => findPlace(s))
            .whereType<PlacePoint>()
            .map((p) => p.toJson())
            .toList(),
        'departure_at': _departure.toUtc().toIso8601String(),
        'available_seats': _seats,
        'preference': _preference,
        'description': _descCtrl.text.trim(),
      });
      ref.read(refreshTickProvider.notifier).state++;
      if (mounted) {
        Navigator.pop(context);
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(content: Text('Journey published!')),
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
      child: _loading
          ? const SizedBox(height: 160, child: Center(child: CircularProgressIndicator()))
          : _vehicles.isEmpty
              ? const Padding(
                  padding: EdgeInsets.symmetric(vertical: 28),
                  child: Text(
                    'Add a car, motorcycle, or scooter in your Profile tab before offering a ride.',
                    textAlign: TextAlign.center,
                  ),
                )
              : SingleChildScrollView(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      const Text('Offer a ride',
                          style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
                      const SizedBox(height: 12),
                      if (_error != null)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 10),
                          child: Text(_error!, style: const TextStyle(color: Colors.redAccent)),
                        ),
                      DropdownButtonFormField<String>(
                        value: _vehicleId,
                        decoration: const InputDecoration(labelText: 'Vehicle'),
                        items: _vehicles
                            .map((v) => DropdownMenuItem(
                                  value: v.id,
                                  child: Text('${v.brand} ${v.model} (${v.registrationNumber})'),
                                ))
                            .toList(),
                        onChanged: (v) {
                          setState(() {
                            _vehicleId = v;
                            final veh = _vehicles.firstWhere((e) => e.id == v);
                            _seats = _seats.clamp(1, veh.passengerSeats);
                          });
                        },
                      ),
                      const SizedBox(height: 10),
                      Row(
                        children: [
                          Expanded(
                            child: DropdownButtonFormField<String>(
                              value: _origin,
                              decoration: const InputDecoration(labelText: 'From'),
                              items: presetPlaces
                                  .map((p) => DropdownMenuItem(value: p.name, child: Text(p.name)))
                                  .toList(),
                              onChanged: (v) => setState(() => _origin = v ?? _origin),
                            ),
                          ),
                          const SizedBox(width: 10),
                          Expanded(
                            child: DropdownButtonFormField<String>(
                              value: _destination,
                              decoration: const InputDecoration(labelText: 'To'),
                              items: presetPlaces
                                  .map((p) => DropdownMenuItem(value: p.name, child: Text(p.name)))
                                  .toList(),
                              onChanged: (v) => setState(() => _destination = v ?? _destination),
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 10),
                      Row(
                        children: [
                          Expanded(
                            child: DropdownButtonFormField<String>(
                              value: _newStop,
                              decoration: const InputDecoration(labelText: 'Add intermediate stop'),
                              items: [
                                const DropdownMenuItem(value: '', child: Text('Choose stop…')),
                                ...presetPlaces.map(
                                    (p) => DropdownMenuItem(value: p.name, child: Text(p.name))),
                              ],
                              onChanged: (v) => setState(() => _newStop = v ?? ''),
                            ),
                          ),
                          const SizedBox(width: 8),
                          OutlinedButton(
                            onPressed: () {
                              if (_newStop.isNotEmpty && !_stops.contains(_newStop)) {
                                setState(() {
                                  _stops.add(_newStop);
                                  _newStop = '';
                                });
                              }
                            },
                            child: const Text('Add'),
                          ),
                        ],
                      ),
                      if (_stops.isNotEmpty) ...[
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 6,
                          children: _stops
                              .map((s) => Chip(
                                    label: Text(s, style: const TextStyle(fontSize: 12)),
                                    onDeleted: () => setState(() => _stops.remove(s)),
                                    visualDensity: VisualDensity.compact,
                                  ))
                              .toList(),
                        ),
                      ],
                      const SizedBox(height: 10),
                      Row(
                        children: [
                          Expanded(
                            child: OutlinedButton.icon(
                              onPressed: _pickDeparture,
                              icon: const Icon(Icons.schedule, size: 18),
                              label: Text(formatDateTime(_departure.toIso8601String())),
                            ),
                          ),
                          const SizedBox(width: 10),
                          SizedBox(
                            width: 90,
                            child: DropdownButtonFormField<int>(
                              value: _seats,
                              decoration: const InputDecoration(labelText: 'Seats'),
                              items: [1, 2, 3, 4, 5, 6, 7, 8]
                                  .map((n) => DropdownMenuItem(value: n, child: Text('$n')))
                                  .toList(),
                              onChanged: (v) => setState(() => _seats = v ?? 1),
                            ),
                          ),
                        ],
                      ),
                      const SizedBox(height: 10),
                      DropdownButtonFormField<String>(
                        value: _preference,
                        decoration: const InputDecoration(labelText: 'Preference'),
                        items: const [
                          DropdownMenuItem(value: 'both', child: Text('Company & expense split')),
                          DropdownMenuItem(value: 'expense_sharing', child: Text('Expense sharing')),
                          DropdownMenuItem(value: 'company', child: Text('Company wanted')),
                        ],
                        onChanged: (v) => setState(() => _preference = v ?? 'both'),
                      ),
                      const SizedBox(height: 10),
                      TextField(
                        controller: _descCtrl,
                        maxLines: 2,
                        decoration: const InputDecoration(labelText: 'Description (optional)'),
                      ),
                      const SizedBox(height: 14),
                      FilledButton(
                        onPressed: _busy ? null : _submit,
                        child: Text(_busy ? 'Publishing…' : 'Publish journey'),
                      ),
                    ],
                  ),
                ),
    );
  }
}

