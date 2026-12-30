import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../core/theme/app_theme.dart';
import '../features/auth/auth_provider.dart';
import '../features/auth/auth_screen.dart';
import '../features/expenses/expenses_screen.dart';
import '../features/journeys/explore_screen.dart';
import '../features/journeys/journeys_screen.dart';
import '../features/journeys/offer_ride_screen.dart';
import '../features/profile/profile_screen.dart';

class AlongApp extends ConsumerWidget {
  const AlongApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final auth = ref.watch(authProvider);

    return MaterialApp(
      title: 'Along',
      debugShowCheckedModeBanner: false,
      theme: AppTheme.light(),
      home: auth.loading
          ? const Scaffold(body: Center(child: CircularProgressIndicator()))
          : auth.authenticated
              ? const _HomeShell()
              : const AuthScreen(),
    );
  }
}

class _HomeShell extends ConsumerStatefulWidget {
  const _HomeShell();

  @override
  ConsumerState<_HomeShell> createState() => _HomeShellState();
}

class _HomeShellState extends ConsumerState<_HomeShell> {
  int _index = 0;

  static const _titles = ['Explore', 'Journeys', 'Expenses', 'Profile'];

  @override
  Widget build(BuildContext context) {
    final pages = const [
      ExploreScreen(),
      JourneysScreen(),
      ExpensesScreen(),
      ProfileScreen(),
    ];

    return Scaffold(
      appBar: AppBar(
        title: Text(_titles[_index], style: const TextStyle(fontWeight: FontWeight.w700)),
      ),
      body: IndexedStack(index: _index, children: pages),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: () {
          showModalBottomSheet(
            context: context,
            isScrollControlled: true,
            showDragHandle: true,
            builder: (_) => const OfferRideSheet(),
          );
        },
        icon: const Icon(Icons.add),
        label: const Text('Offer Ride'),
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _index,
        onDestinationSelected: (i) => setState(() => _index = i),
        destinations: const [
          NavigationDestination(icon: Icon(Icons.explore_outlined), label: 'Explore'),
          NavigationDestination(icon: Icon(Icons.route_outlined), label: 'Journeys'),
          NavigationDestination(icon: Icon(Icons.receipt_long_outlined), label: 'Expenses'),
          NavigationDestination(icon: Icon(Icons.person_outline), label: 'Profile'),
        ],
      ),
    );
  }
}

