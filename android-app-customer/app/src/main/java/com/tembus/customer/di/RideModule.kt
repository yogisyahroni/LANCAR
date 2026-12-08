package com.tembus.customer.di

import com.tembus.customer.data.api.TEMBUSApiService
import com.tembus.customer.data.repository.RideEmergencyContactsRepository
import com.tembus.customer.data.repository.RideRepository
import com.tembus.customer.data.repository.RideStageRepository
import com.tembus.customer.data.repository.RetrofitRideEmergencyContactsRepository
import com.tembus.customer.data.repository.RetrofitRideRepository
import com.tembus.customer.data.repository.RetrofitRideStageRepository
import com.tembus.customer.ui.screens.ride.GovernedRideFunnelSink
import com.tembus.customer.ui.screens.ride.RideFunnelSink
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import javax.inject.Singleton

/** RH-022..RH-025 (paket 06): wiring repository ride untuk Hilt. */
@Module
@InstallIn(SingletonComponent::class)
object RideModule {

    @Provides
    @Singleton
    fun provideRideRepository(api: TEMBUSApiService): RideRepository =
        RetrofitRideRepository(api)

    @Provides
    @Singleton
    fun provideRideEmergencyContactsRepository(api: TEMBUSApiService): RideEmergencyContactsRepository =
        RetrofitRideEmergencyContactsRepository(api)

    @Provides
    @Singleton
    fun provideRideFunnelSink(sink: GovernedRideFunnelSink): RideFunnelSink = sink

    @Provides
    @Singleton
    fun provideRideStageRepository(api: TEMBUSApiService): RideStageRepository =
        RetrofitRideStageRepository(api)
}
