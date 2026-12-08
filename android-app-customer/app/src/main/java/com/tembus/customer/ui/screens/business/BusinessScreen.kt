package com.tembus.customer.ui.screens.business

import android.content.ClipData
import androidx.compose.material3.MaterialTheme
import android.content.ClipboardManager
import android.content.Context
import android.net.Uri
import android.Manifest
import android.content.pm.PackageManager
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.ContentCopy
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Image
import androidx.compose.material.icons.filled.Link
import androidx.compose.material.icons.filled.Store
import androidx.compose.material3.*
import com.tembus.customer.ui.localization.CustomerText as Text
import com.tembus.customer.ui.localization.CustomerTextCatalog
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.navigation.compose.hiltViewModel
import androidx.core.content.ContextCompat
import coil.compose.AsyncImage
import com.tembus.customer.ui.components.createCameraCaptureUri
import com.tembus.customer.ui.theme.Primary

private val BusinessCanvas @Composable get() = MaterialTheme.colorScheme.background // Figma: TEMBUS - Profil Bisnis & E-Faktur

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BusinessScreen(
    viewModel: BusinessViewModel = hiltViewModel(),
    onBackClick: () -> Unit
) {
    val state by viewModel.uiState.collectAsState()
    val form by viewModel.formState.collectAsState()
    val storeName by viewModel.storeName.collectAsState()
    val services by viewModel.services.collectAsState()
    
    val context = LocalContext.current
    val scrollState = rememberScrollState()

    var pendingCameraUri by remember { mutableStateOf<Uri?>(null) }
    var cameraError by remember { mutableStateOf<String?>(null) }

    val cameraLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.TakePicture()
    ) { captured ->
        val uri = pendingCameraUri
        pendingCameraUri = null
        if (captured && uri != null) {
            viewModel.updateForm { it.copy(imageUri = uri) }
            cameraError = null
        } else if (uri != null) {
            context.contentResolver.delete(uri, null, null)
            cameraError = "Foto belum tersimpan. Coba ambil ulang dari kamera."
        }
    }

    val cameraPermissionLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) {
            val uri = createCameraCaptureUri(context, "tembus-package")
            if (uri == null) {
                cameraError = "Kamera belum dapat disiapkan. Coba lagi."
            } else {
                pendingCameraUri = uri
                cameraLauncher.launch(uri)
            }
        } else {
            cameraError = "Izin kamera diperlukan untuk mengambil foto barang."
        }
    }

    fun launchCamera() {
        if (ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA) == PackageManager.PERMISSION_GRANTED) {
            val uri = createCameraCaptureUri(context, "tembus-package")
            if (uri == null) {
                cameraError = "Kamera belum dapat disiapkan. Coba lagi."
            } else {
                pendingCameraUri = uri
                cameraLauncher.launch(uri)
            }
        } else {
            cameraPermissionLauncher.launch(Manifest.permission.CAMERA)
        }
    }

    Scaffold(
        containerColor = BusinessCanvas,
        topBar = {
            TopAppBar(
                title = { Text("Profil Bisnis & E-Faktur", fontWeight = FontWeight.Bold) },
                navigationIcon = {
                    IconButton(onClick = onBackClick) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = CustomerTextCatalog.translate("Kembali"))
                    }
                },
                colors = TopAppBarDefaults.topAppBarColors(
                    containerColor = BusinessCanvas,
                    titleContentColor = MaterialTheme.colorScheme.onSurface,
                    navigationIconContentColor = MaterialTheme.colorScheme.onSurface
                )
            )
        }
    ) { padding ->
        Box(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
                .background(BusinessCanvas)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .verticalScroll(scrollState)
                    .padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(20.dp)
            ) {
                // Store Info Header
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(16.dp))
                        .background(Color(0xFF006640))
                        .padding(16.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Box(
                        modifier = Modifier
                            .size(48.dp)
                            .clip(RoundedCornerShape(12.dp))
                            .background(Color.White.copy(alpha = 0.14f)),
                        contentAlignment = Alignment.Center
                    ) {
                        Icon(Icons.Default.Store, contentDescription = "", tint = Color.White)
                    }
                    Spacer(modifier = Modifier.width(16.dp))
                    Column(Modifier.weight(1f)) {
                        Text("PROFIL BISNIS", fontSize = 12.sp, fontWeight = FontWeight.ExtraBold, color = Color(0xFFA9D4C0), letterSpacing = 1.sp)
                        Text(storeName.ifEmpty { "Data bisnis belum tersedia" }, fontSize = 18.sp, fontWeight = FontWeight.Bold, color = Color.White)
                        Text("Data akun tersinkron dari server", fontSize = 11.sp, color = Color.White.copy(alpha = 0.78f))
                    }
                    Surface(
                        color = Color.White.copy(alpha = 0.14f),
                        shape = RoundedCornerShape(999.dp),
                    ) {
                        Text("SERVER", color = Color.White, fontSize = 11.sp, fontWeight = FontWeight.Black, modifier = Modifier.padding(horizontal = 8.dp, vertical = 5.dp))
                    }
                }

                Card(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(16.dp),
                    colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surface),
                    elevation = CardDefaults.cardElevation(defaultElevation = 1.dp),
                ) {
                    Row(
                        modifier = Modifier.padding(14.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Box(
                            modifier = Modifier
                                .size(42.dp)
                                .clip(RoundedCornerShape(12.dp))
                                .background(Primary.copy(alpha = 0.10f)),
                            contentAlignment = Alignment.Center,
                        ) {
                            Icon(Icons.Default.Description, contentDescription = null, tint = Primary)
                        }
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text("E-Faktur & invoice", fontWeight = FontWeight.Bold)
                            Text(
                                "Dokumen mengikuti invoice server setelah pembayaran terkonfirmasi.",
                                fontSize = 12.sp,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                        Text("Menunggu transaksi", fontSize = 11.sp, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }

                // Image Picker
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("FOTO BARANG", fontSize = 12.sp, fontWeight = FontWeight.ExtraBold, color = MaterialTheme.colorScheme.onSurfaceVariant, letterSpacing = 1.sp)
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(150.dp)
                            .clip(RoundedCornerShape(16.dp))
                            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.55f))
                            .border(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = 0.55f), RoundedCornerShape(16.dp))
                            .clickable { launchCamera() },
                        contentAlignment = Alignment.Center
                    ) {
                        if (form.imageUri != null) {
                            AsyncImage(
                                model = form.imageUri,
                                contentDescription = CustomerTextCatalog.translate("Foto Barang"),
                                modifier = Modifier.fillMaxSize(),
                                contentScale = ContentScale.Crop
                            )
                        } else {
                            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                Icon(Icons.Default.Image, contentDescription = "", tint = MaterialTheme.colorScheme.onSurfaceVariant)
                                Spacer(modifier = Modifier.height(8.dp))
                                Text("Ketuk untuk mengambil foto", color = MaterialTheme.colorScheme.onSurfaceVariant, fontSize = 14.sp)
                            }
                        }
                    }
                    cameraError?.let { Text(it, color = MaterialTheme.colorScheme.error, fontSize = 12.sp) }
                }

                // Item Details
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("DETAIL BARANG", fontSize = 12.sp, fontWeight = FontWeight.ExtraBold, color = MaterialTheme.colorScheme.onSurfaceVariant, letterSpacing = 1.sp)
                    OutlinedTextField(
                        value = form.itemName,
                        onValueChange = { viewModel.updateForm { f -> f.copy(itemName = it) } },
                        label = { Text("Nama Barang") },
                        modifier = Modifier.fillMaxWidth(),
                        singleLine = true,
                        shape = RoundedCornerShape(16.dp),
                        colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = Primary, focusedLabelColor = Primary)
                    )
                    OutlinedTextField(
                        value = if (form.itemPrice == 0L) "" else form.itemPrice.toString(),
                        onValueChange = { v -> viewModel.updateForm { f -> f.copy(itemPrice = v.toLongOrNull() ?: 0L) } },
                        label = { Text("Harga Barang (Rp)") },
                        modifier = Modifier.fillMaxWidth(),
                        singleLine = true,
                        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                        shape = RoundedCornerShape(16.dp),
                        colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = Primary, focusedLabelColor = Primary)
                    )
                }

                // Delivery Info
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("PENGIRIMAN", fontSize = 12.sp, fontWeight = FontWeight.ExtraBold, color = MaterialTheme.colorScheme.onSurfaceVariant, letterSpacing = 1.sp)
                    
                    var expanded by remember { mutableStateOf(false) }
                    ExposedDropdownMenuBox(
                        expanded = expanded,
                        onExpandedChange = { expanded = !expanded }
                    ) {
                        OutlinedTextField(
                            value = services.find { it.code == form.serviceCode }?.name ?: "Pilih Layanan",
                            onValueChange = {},
                            readOnly = true,
                            label = { Text("Layanan") },
                            trailingIcon = { ExposedDropdownMenuDefaults.TrailingIcon(expanded = expanded) },
                            modifier = Modifier.menuAnchor().fillMaxWidth(),
                            shape = RoundedCornerShape(16.dp),
                            colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = Primary, focusedLabelColor = Primary)
                        )
                        ExposedDropdownMenu(
                            expanded = expanded,
                            onDismissRequest = { expanded = false }
                        ) {
                            services.forEach { service ->
                                DropdownMenuItem(
                                    text = { Text(service.name) },
                                    onClick = {
                                        viewModel.updateForm { f -> f.copy(serviceCode = service.code) }
                                        expanded = false
                                    }
                                )
                            }
                        }
                    }

                    OutlinedTextField(
                        value = form.pickupAddress,
                        onValueChange = { viewModel.updateForm { f -> f.copy(pickupAddress = it) } },
                        label = { Text("Alamat Pengambilan (Toko)") },
                        modifier = Modifier.fillMaxWidth(),
                        maxLines = 3,
                        shape = RoundedCornerShape(16.dp),
                        colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = Primary, focusedLabelColor = Primary)
                    )
                    
                    OutlinedTextField(
                        value = form.dropoffAddress,
                        onValueChange = { viewModel.updateForm { f -> f.copy(dropoffAddress = it) } },
                        label = { Text("Alamat Pengiriman (Customer)") },
                        modifier = Modifier.fillMaxWidth(),
                        maxLines = 3,
                        shape = RoundedCornerShape(16.dp),
                        colors = OutlinedTextFieldDefaults.colors(focusedBorderColor = Primary, focusedLabelColor = Primary)
                    )
                }

                Spacer(modifier = Modifier.height(16.dp))

                Button(
                    onClick = { viewModel.generatePaymentLink(context) },
                    modifier = Modifier.fillMaxWidth().height(56.dp),
                    enabled = state !is BusinessUiState.Loading,
                    colors = ButtonDefaults.buttonColors(containerColor = Primary),
                    shape = RoundedCornerShape(16.dp)
                ) {
                    if (state is BusinessUiState.Loading) {
                        CircularProgressIndicator(color = Color.White, modifier = Modifier.size(24.dp))
                    } else {
                        Text("Generate Link", fontWeight = FontWeight.Bold, fontSize = 16.sp)
                    }
                }

                if (state is BusinessUiState.Error) {
                    Text((state as BusinessUiState.Error).message, color = Color.Red, fontSize = 14.sp)
                }

                if (state is BusinessUiState.Success) {
                    val url = (state as BusinessUiState.Success).generatedUrl
                    Surface(
                        modifier = Modifier.fillMaxWidth().padding(top = 16.dp),
                        shape = RoundedCornerShape(16.dp),
                        color = Primary.copy(alpha = 0.05f),
                        border = BorderStroke(1.dp, Primary.copy(alpha = 0.2f))
                    ) {
                        Column(
                            modifier = Modifier.padding(20.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(16.dp)
                        ) {
                            Icon(Icons.Default.Link, contentDescription = "", tint = Primary, modifier = Modifier.size(48.dp))
                            Text("Payment Link Berhasil Dibuat!", fontWeight = FontWeight.Bold, color = Primary, fontSize = 16.sp)
                            
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .background(MaterialTheme.colorScheme.surface, RoundedCornerShape(12.dp))
                                    .border(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = 0.55f), RoundedCornerShape(12.dp))
                                    .padding(16.dp)
                            ) {
                                Text(url, color = Color.DarkGray, fontSize = 14.sp)
                            }
                            
                            Button(
                                onClick = {
                                    val clipboard = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                                    val clip = ClipData.newPlainText("Payment Link", url)
                                    clipboard.setPrimaryClip(clip)
                                    Toast.makeText(context, "Link disalin!", Toast.LENGTH_SHORT).show()
                                    onBackClick()
                                },
                                colors = ButtonDefaults.buttonColors(containerColor = Primary),
                                shape = RoundedCornerShape(12.dp),
                                modifier = Modifier.fillMaxWidth().height(48.dp)
                            ) {
                                Icon(Icons.Default.ContentCopy, contentDescription = "", modifier = Modifier.size(18.dp))
                                Spacer(modifier = Modifier.width(8.dp))
                                Text("Salin Link & Kembali", fontWeight = FontWeight.Bold)
                            }
                        }
                    }
                }
                
                Spacer(modifier = Modifier.height(40.dp))
            }
        }
    }
}
