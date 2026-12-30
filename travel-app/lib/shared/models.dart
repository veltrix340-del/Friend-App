class UserProfile {
  final String id;
  final String fullName;
  final String? email;
  final String? phone;
  final String bio;
  final List<String> languages;
  final List<String> interests;
  final int completedJourneys;
  final double ratingAvg;
  final String verificationStatus;

  UserProfile({
    required this.id,
    required this.fullName,
    this.email,
    this.phone,
    required this.bio,
    required this.languages,
    required this.interests,
    required this.completedJourneys,
    required this.ratingAvg,
    required this.verificationStatus,
  });

  factory UserProfile.fromJson(Map<String, dynamic> j) => UserProfile(
        id: j['id'] as String,
        fullName: j['full_name'] as String,
        email: j['email'] as String?,
        phone: j['phone'] as String?,
        bio: (j['bio'] ?? '') as String,
        languages: List<String>.from(j['languages'] ?? const []),
        interests: List<String>.from(j['travel_interests'] ?? const []),
        completedJourneys: (j['completed_journeys'] ?? 0) as int,
        ratingAvg: ((j['rating_avg'] ?? 0) as num).toDouble(),
        verificationStatus: (j['verification_status'] ?? 'unverified') as String,
      );
}

class Vehicle {
  final String id;
  final String vehicleType;
  final String brand;
  final String model;
  final String registrationNumber;
  final int passengerSeats;
  final String verificationStatus;

  Vehicle({
    required this.id,
    required this.vehicleType,
    required this.brand,
    required this.model,
    required this.registrationNumber,
    required this.passengerSeats,
    required this.verificationStatus,
  });

  factory Vehicle.fromJson(Map<String, dynamic> j) => Vehicle(
        id: j['id'] as String,
        vehicleType: j['vehicle_type'] as String,
        brand: j['brand'] as String,
        model: j['model'] as String,
        registrationNumber: j['registration_number'] as String,
        passengerSeats: (j['passenger_seats'] as num).toInt(),
        verificationStatus: (j['verification_status'] ?? 'pending') as String,
      );
}

class JourneyBrowseItem {
  final String journeyId;
  final String originName;
  final String destinationName;
  final String departureAt;
  final int availableSeats;
  final String preference;
  final String vehicleType;
  final String ownerName;
  final double ownerRating;

  JourneyBrowseItem({
    required this.journeyId,
    required this.originName,
    required this.destinationName,
    required this.departureAt,
    required this.availableSeats,
    required this.preference,
    required this.vehicleType,
    required this.ownerName,
    required this.ownerRating,
  });

  factory JourneyBrowseItem.fromJson(Map<String, dynamic> j) => JourneyBrowseItem(
        journeyId: j['journey_id'] as String,
        originName: j['origin_name'] as String,
        destinationName: j['destination_name'] as String,
        departureAt: j['departure_at'] as String,
        availableSeats: (j['available_seats'] as num).toInt(),
        preference: j['preference'] as String,
        vehicleType: j['vehicle_type'] as String,
        ownerName: j['owner_name'] as String,
        ownerRating: ((j['owner_rating'] ?? 0) as num).toDouble(),
      );
}

class JourneyMatchItem {
  final String journeyId;
  final double score;
  final double overlapPct;
  final String matchType;
  final List<String> reasons;

  JourneyMatchItem({
    required this.journeyId,
    required this.score,
    required this.overlapPct,
    required this.matchType,
    required this.reasons,
  });

  factory JourneyMatchItem.fromJson(Map<String, dynamic> j) => JourneyMatchItem(
        journeyId: j['journey_id'] as String,
        score: ((j['score'] ?? 0) as num).toDouble(),
        overlapPct: ((j['overlap_pct'] ?? 0) as num).toDouble(),
        matchType: j['match_type'] as String,
        reasons: List<String>.from(j['reasons'] ?? const []),
      );
}

class MyJourney {
  final String id;
  final String originName;
  final String destinationName;
  final String departureAt;
  final int availableSeats;
  final String status;
  final String role;

  MyJourney({
    required this.id,
    required this.originName,
    required this.destinationName,
    required this.departureAt,
    required this.availableSeats,
    required this.status,
    required this.role,
  });

  factory MyJourney.fromJson(Map<String, dynamic> j) => MyJourney(
        id: j['id'] as String,
        originName: j['origin_name'] as String,
        destinationName: j['destination_name'] as String,
        departureAt: j['departure_at'] as String,
        availableSeats: (j['available_seats'] as num).toInt(),
        status: j['status'] as String,
        role: j['role'] as String,
      );
}

