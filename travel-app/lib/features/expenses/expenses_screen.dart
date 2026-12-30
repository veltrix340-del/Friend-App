import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../core/api/api_client.dart';
import '../../core/utils/places.dart';
import '../../shared/models.dart';
import '../auth/auth_provider.dart';

class ExpensesScreen extends ConsumerStatefulWidget {
  const ExpensesScreen({super.key});

  @override
  ConsumerState<ExpensesScreen> createState() => _ExpensesScreenState();
}

class _ExpensesScreenState extends ConsumerState<ExpensesScreen> {
  List<MyJourney> _journeys = [];
  String? _selectedId;
  List<Map<String, dynamic>> _shares = [];
  List<Map<String, dynamic>> _payments = [];
  String? _error;

  @override
  void initState() {
    super.initState();
    _loadJourneys();
  }

  Future<void> _loadJourneys() async {
    try {
      final res = await ref.read(apiClientProvider).dio.get('/journeys/mine');
      final list = (res.data as List)
          .map((e) => MyJourney.fromJson(e as Map<String, dynamic>))
          .toList();
      setState(() {
        _journeys = list;
        if (list.isNotEmpty) _selectedId ??= list.first.id;
      });
      if (_selectedId != null) await _loadDetails(_selectedId!);
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    }
  }

  Future<void> _loadDetails(String journeyId) async {
    try {
      final dio = ref.read(apiClientProvider).dio;
      final res = await Future.wait([
        dio.get('/journeys/$journeyId/expenses'),
        dio.get('/journeys/$journeyId/payments'),
      ]);
      setState(() {
        _shares = (res[0].data as List).cast<Map<String, dynamic>>();
        _payments = (res[1].data as List).cast<Map<String, dynamic>>();
        _error = null;
      });
    } catch (e) {
      setState(() => _error = ApiClient.extractError(e));
    }
  }

  void _showAddExpense() {
    if (_selectedId == null) return;
    String category = 'petrol';
    String splitMethod = 'equal';
    final amtCtrl = TextEditingController();
    final descCtrl = TextEditingController();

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
              const Text('Add journey expense',
                  style: TextStyle(fontSize: 18, fontWeight: FontWeight.w700)),
              const SizedBox(height: 12),
              DropdownButtonFormField<String>(
                value: category,
                decoration: const InputDecoration(labelText: 'Category'),
                items: const [
                  DropdownMenuItem(value: 'petrol', child: Text('Petrol')),
                  DropdownMenuItem(value: 'diesel', child: Text('Diesel')),
                  DropdownMenuItem(value: 'toll', child: Text('Toll')),
                  DropdownMenuItem(value: 'parking', child: Text('Parking')),
                  DropdownMenuItem(value: 'other', child: Text('Other')),
                ],
                onChanged: (v) => setSheet(() => category = v ?? 'petrol'),
              ),
              const SizedBox(height: 10),
              TextField(
                controller: amtCtrl,
                keyboardType: const TextInputType.numberWithOptions(decimal: true),
                decoration: const InputDecoration(labelText: 'Amount (₹)'),
              ),
              const SizedBox(height: 10),
              DropdownButtonFormField<String>(
                value: splitMethod,
                decoration: const InputDecoration(labelText: 'Split method'),
                items: const [
                  DropdownMenuItem(value: 'equal', child: Text('Equal split')),
                  DropdownMenuItem(value: 'distance', child: Text('Distance-based split')),
                ],
                onChanged: (v) => setSheet(() => splitMethod = v ?? 'equal'),
              ),
              const SizedBox(height: 10),
              TextField(
                controller: descCtrl,
                decoration: const InputDecoration(labelText: 'Note (optional)'),
              ),
              const SizedBox(height: 14),
              FilledButton(
                onPressed: () async {
                  final paise = ((double.tryParse(amtCtrl.text) ?? 0) * 100).round();
                  if (paise <= 0) return;
                  try {
                    await ref.read(apiClientProvider).dio.post(
                      '/journeys/$_selectedId/expenses',
                      data: {
                        'category': category,
                        'description': descCtrl.text.trim(),
                        'amount_paise': paise,
                        'split_method': splitMethod,
                      },
                    );
                    if (ctx.mounted) Navigator.pop(ctx);
                    await _loadDetails(_selectedId!);
                  } catch (e) {
                    setState(() => _error = ApiClient.extractError(e));
                  }
                },
                child: const Text('Save expense'),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _recordPayment(String shareId, int amountPaise) async {
    String method = 'upi_external';
    final refCtrl = TextEditingController();
    await showDialog(
      context: context,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDlg) => AlertDialog(
          title: Text('Mark ${formatRupees(amountPaise)} paid'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              DropdownButtonFormField<String>(
                value: method,
                decoration: const InputDecoration(labelText: 'Method'),
                items: const [
                  DropdownMenuItem(value: 'upi_external', child: Text('External UPI')),
                  DropdownMenuItem(value: 'cash', child: Text('Cash')),
                ],
                onChanged: (v) => setDlg(() => method = v ?? 'upi_external'),
              ),
              const SizedBox(height: 10),
              TextField(
                controller: refCtrl,
                decoration: const InputDecoration(labelText: 'UTR / note (optional)'),
              ),
            ],
          ),
          actions: [
            TextButton(onPressed: () => Navigator.pop(ctx), child: const Text('Cancel')),
            FilledButton(
              onPressed: () async {
                try {
                  await ref.read(apiClientProvider).dio.post(
                    '/expense-shares/$shareId/payments',
                    data: {
                      'amount_paise': amountPaise,
                      'method': method,
                      'reference': refCtrl.text.trim(),
                    },
                  );
                  if (ctx.mounted) Navigator.pop(ctx);
                  if (_selectedId != null) await _loadDetails(_selectedId!);
                } catch (e) {
                  setState(() => _error = ApiClient.extractError(e));
                }
              },
              child: const Text('Submit'),
            ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final me = ref.watch(authProvider).userId;
    MyJourney? current;
    for (final j in _journeys) {
      if (j.id == _selectedId) current = j;
    }

    return RefreshIndicator(
      onRefresh: _loadJourneys,
      child: ListView(
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 96),
        children: [
          Card(
            child: Padding(
              padding: const EdgeInsets.all(14),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (_journeys.isEmpty)
                    const Text('Join or offer a journey to track shared expenses.')
                  else ...[
                    DropdownButtonFormField<String>(
                      value: _selectedId,
                      decoration: const InputDecoration(labelText: 'Select journey'),
                      items: _journeys
                          .map((j) => DropdownMenuItem(
                                value: j.id,
                                child: Text('${j.originName} → ${j.destinationName} (${j.role})'),
                              ))
                          .toList(),
                      onChanged: (v) {
                        if (v != null) {
                          setState(() => _selectedId = v);
                          _loadDetails(v);
                        }
                      },
                    ),
                    if (current?.role == 'driver') ...[
                      const SizedBox(height: 10),
                      FilledButton.icon(
                        onPressed: _showAddExpense,
                        icon: const Icon(Icons.add, size: 18),
                        label: const Text('Add expense'),
                      ),
                    ],
                  ],
                ],
              ),
            ),
          ),
          if (_error != null)
            Padding(
              padding: const EdgeInsets.only(top: 10),
              child: Text(_error!, style: const TextStyle(color: Colors.redAccent)),
            ),
          const SizedBox(height: 14),
          ..._shares.map((s) {
            final isMe = s['user_id'] == me;
            final amt = (s['share_paise'] as num).toInt();
            final status = s['share_status'] as String;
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
                          Text(
                            '${s['category']} · ${formatRupees((s['total_paise'] as num).toInt())}',
                            style: const TextStyle(fontWeight: FontWeight.w600),
                          ),
                          Chip(label: Text(status), visualDensity: VisualDensity.compact),
                        ],
                      ),
                      Text(
                        '${isMe ? "Your share" : "Traveller share"}: ${formatRupees(amt)} (${s['split_method']})',
                        style: const TextStyle(fontSize: 13, color: Colors.black54),
                      ),
                      if (isMe && status != 'settled') ...[
                        const SizedBox(height: 8),
                        Wrap(
                          spacing: 8,
                          children: [
                            if (s['approval'] == 'pending')
                              OutlinedButton(
                                onPressed: () async {
                                  await ref
                                      .read(apiClientProvider)
                                      .dio
                                      .post('/expenses/${s['expense_id']}/approve');
                                  if (_selectedId != null) await _loadDetails(_selectedId!);
                                },
                                child: const Text('Approve'),
                              ),
                            FilledButton(
                              onPressed: () => _recordPayment(s['share_id'] as String, amt),
                              child: const Text('Mark paid'),
                            ),
                          ],
                        ),
                      ],
                    ],
                  ),
                ),
              ),
            );
          }),
          if (_payments.isNotEmpty) ...[
            const SizedBox(height: 8),
            const Text('Payments', style: TextStyle(fontWeight: FontWeight.w600, fontSize: 15)),
            const SizedBox(height: 8),
            ..._payments.map((p) {
              final canConfirm = p['receiver_id'] == me && p['status'] == 'claimed';
              return Padding(
                padding: const EdgeInsets.only(bottom: 8),
                child: Card(
                  child: ListTile(
                    title: Text(
                      '${formatRupees((p['amount_paise'] as num).toInt())} · ${p['method'] == 'upi_external' ? 'UPI' : 'Cash'}',
                    ),
                    subtitle: Text('Status: ${p['status']}'),
                    trailing: canConfirm
                        ? FilledButton(
                            onPressed: () async {
                              await ref
                                  .read(apiClientProvider)
                                  .dio
                                  .post('/payments/${p['id']}/confirm');
                              if (_selectedId != null) await _loadDetails(_selectedId!);
                            },
                            child: const Text('Confirm'),
                          )
                        : null,
                  ),
                ),
              );
            }),
          ],
        ],
      ),
    );
  }
}

