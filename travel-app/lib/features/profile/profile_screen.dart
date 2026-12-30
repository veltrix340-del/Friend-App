import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../core/api/api_client.dart';
import '../../shared/models.dart';
import '../auth/auth_provider.dart';

class ProfileScreen extends ConsumerStatefulWidget {
  const ProfileScreen({super.key});

  @override
  ConsumerState<ProfileScreen> createState() => _ProfileScreenState();
}

class _ProfileScreenState extends ConsumerState<ProfileScreen> {
  UserProfile? _profile;
  List<Vehicle> _vehicles = [];
  List<Map<String, dynamic>> _notifications = [];
  String? _error;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final dio = ref.read(apiClientProvider).dio;
      final res = await Future.wait([
        dio.get('/users/me'),
        dio.get('/vehicles'),
        dio.get('/notifications'),
      ]);
      setState(() {
        _profile = UserProfile.fromJson(res[0].data as Map<String, dynamic>);
        _vehicles = (res[1].data as List)
            .map((e) => Vehicle.fromJson(e as Map<String, dynamic>))
            .toList();
        _notifications = (res[2].data as List).cast<Map<String, dynamic>>();
        _error = null;
      });
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    }
  }

  void _showAddVehicle() {
    String type = 'car';
    final brandCtrl = TextEditingController();
    final modelCtrl = TextEditingController();
    final regCtrl = TextEditingController();
    int seats = 3;

    showModalBottomSheet(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setSheet) => Padding(
          padding: EdgeInsets.fromLTRB(20, 0, 20, 20 + MediaQuery.of(ctx).viewInsets.bottom),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              const Text('Add vehicle',
                  style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
              const SizedBox(height: 12),
              DropdownButtonFormField<String>(
                value: type,
                decoration: const InputDecoration(labelText: 'Vehicle type'),
                items: const [
                  DropdownMenuItem(value: 'car', child: Text('Car')),
                  DropdownMenuItem(value: 'motorcycle', child: Text('Motorcycle')),
                  DropdownMenuItem(value: 'scooter', child: Text('Scooter')),
                ],
                onChanged: (v) => setSheet(() {
                  type = v ?? 'car';
                  if (type != 'car') seats = 1;
                }),
              ),
              const SizedBox(height: 10),
              TextField(controller: brandCtrl, decoration: const InputDecoration(labelText: 'Brand')),
              const SizedBox(height: 10),
              TextField(controller: modelCtrl, decoration: const InputDecoration(labelText: 'Model')),
              const SizedBox(height: 10),
              TextField(
                controller: regCtrl,
                textCapitalization: TextCapitalization.characters,
                decoration: const InputDecoration(labelText: 'Registration number'),
              ),
              if (type == 'car') ...[
                const SizedBox(height: 10),
                DropdownButtonFormField<int>(
                  value: seats,
                  decoration: const InputDecoration(labelText: 'Passenger seats'),
                  items: [1, 2, 3, 4, 5, 6, 7, 8]
                      .map((n) => DropdownMenuItem(value: n, child: Text('$n')))
                      .toList(),
                  onChanged: (v) => setSheet(() => seats = v ?? 3),
                ),
              ],
              const SizedBox(height: 14),
              FilledButton(
                onPressed: () async {
                  try {
                    await ref.read(apiClientProvider).dio.post('/vehicles', data: {
                      'vehicle_type': type,
                      'brand': brandCtrl.text.trim(),
                      'model': modelCtrl.text.trim(),
                      'registration_number': regCtrl.text.trim().toUpperCase(),
                      'passenger_seats': type == 'car' ? seats : 1,
                    });
                    if (ctx.mounted) Navigator.pop(ctx);
                    await _load();
                  } catch (e) {
                    setState(() => _error = ApiClient.extractError(e));
                  }
                },
                child: const Text('Save vehicle'),
              ),
            ],
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    return RefreshIndicator(
      onRefresh: _load,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 96),
        children: [
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: Text(_error!, style: const TextStyle(color: Colors.redAccent)),
            ),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          _profile?.fullName ?? 'Loading…',
                          style: const TextStyle(fontSize: 18, fontWeight: FontWeight.w700),
                        ),
                        if (_profile != null)
                          Text(
                            _profile!.email ?? _profile!.phone ?? '',
                            style: const TextStyle(fontSize: 12, color: Colors.black54),
                          ),
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 6,
                          children: [
                            Chip(
                              label: Text('${_profile?.completedJourneys ?? 0} trips'),
                              visualDensity: VisualDensity.compact,
                            ),
                            Chip(
                              label: Text(_profile != null && _profile!.ratingAvg > 0
                                  ? '${_profile!.ratingAvg.toStringAsFixed(1)} ★'
                                  : 'New'),
                              visualDensity: VisualDensity.compact,
                            ),
                          ],
                        ),
                      ],
                    ),
                  ),
                  OutlinedButton.icon(
                    onPressed: () => ref.read(authProvider.notifier).logout(),
                    icon: const Icon(Icons.logout, size: 16),
                    label: const Text('Logout'),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 16),
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              const Text('My vehicles',
                  style: TextStyle(fontSize: 15, fontWeight: FontWeight.w600)),
              TextButton.icon(
                onPressed: _showAddVehicle,
                icon: const Icon(Icons.add, size: 18),
                label: const Text('Add'),
              ),
            ],
          ),
          if (_vehicles.isEmpty)
            const Card(
              child: Padding(
                padding: EdgeInsets.all(16),
                child: Text('No vehicles registered yet.'),
              ),
            )
          else
            ..._vehicles.map((v) => Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Card(
                    child: ListTile(
                      leading: Icon(
                        v.vehicleType == 'car' ? Icons.directions_car : Icons.two_wheeler,
                      ),
                      title: Text('${v.brand} ${v.model}'),
                      subtitle: Text('${v.registrationNumber} · ${v.passengerSeats} seat(s)'),
                      trailing: IconButton(
                        icon: const Icon(Icons.delete_outline, color: Colors.redAccent),
                        onPressed: () async {
                          await ref.read(apiClientProvider).dio.delete('/vehicles/${v.id}');
                          await _load();
                        },
                      ),
                    ),
                  ),
                )),
          const SizedBox(height: 16),
          Text('Notifications (${_notifications.length})',
              style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w600)),
          const SizedBox(height: 8),
          if (_notifications.isEmpty)
            const Card(
              child: Padding(
                padding: EdgeInsets.all(16),
                child: Text('No notifications yet.'),
              ),
            )
          else
            ..._notifications.map((n) => Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Card(
                    child: ListTile(
                      title: Text(n['title'] as String,
                          style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14)),
                      subtitle: Text(n['body'] as String),
                      trailing: n['read_at'] == null
                          ? TextButton(
                              onPressed: () async {
                                await ref
                                    .read(apiClientProvider)
                                    .dio
                                    .post('/notifications/${n['id']}/read');
                                await _load();
                              },
                              child: const Text('Read'),
                            )
                          : null,
                    ),
                  ),
                )),
        ],
      ),
    );
  }
}

