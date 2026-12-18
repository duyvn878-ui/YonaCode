#include <iostream>
#include <string>
#include <cstdint>
#include <cassert>
#include <cstring>
#include <iomanip>
#include <cuda_runtime.h>

// Forward declaration of Yona CUDA functions
extern "C" bool init_yona_cuda_device();
extern "C" bool run_yona_cuda_miner(
    const uint8_t* header_hash,
    const uint8_t* target,
    uint64_t base_nonce,
    uint32_t threads_per_block,
    uint32_t number_of_blocks,
    uint64_t* out_nonce
);
extern "C" void run_yona_single_hash(
    const uint8_t* header_hash,
    uint64_t nonce,
    uint8_t* out_hash
);

void test_easy_yona_difficulty() {
    std::cout << "[TEST] Running Easy Yona Difficulty Test..." << std::endl;
    
    uint8_t header_hash[32];
    memset(header_hash, 0x01, 32);

    // Target = Max U256 (everything is accepted)
    uint8_t target[32];
    memset(target, 0xff, 32);

    uint64_t found_nonce = 0;
    bool success = run_yona_cuda_miner(
        header_hash, target,
        10000, 256, 16, &found_nonce
    );
    
    assert(success == true);
    assert(found_nonce >= 10000);
    
    std::cout << "[TEST] Easy Yona Difficulty Test Passed! Found Nonce: " << found_nonce << std::endl;
}

void test_yona_single_hash_value() {
    std::cout << "[TEST] Running Single Hash Value Output Test..." << std::endl;
    
    uint8_t header_hash[32];
    // Fill header_hash with sequential values: 0, 1, 2, ...
    for (int i = 0; i < 32; i++) {
        header_hash[i] = (uint8_t)i;
    }
    
    uint64_t nonce = 88888888;
    uint8_t out_hash[32];
    
    run_yona_single_hash(header_hash, nonce, out_hash);
    
    std::cout << "[TEST] GPU Hash Result for nonce 88888888: " << std::hex << std::setfill('0');
    for (int i = 0; i < 32; i++) {
        std::cout << std::setw(2) << (int)out_hash[i];
    }
    std::cout << std::dec << std::endl;
}

int main() {
    std::cout << "===========================================" << std::endl;
    std::cout << "🧪 YonaCode GPU Miner CUDA Unit Test (YONA HASH)" << std::endl;
    std::cout << "===========================================" << std::endl;

    if (!init_yona_cuda_device()) {
        std::cerr << "❌ Failed to initialize Yona CUDA device!" << std::endl;
        return 1;
    }

    try {
        test_easy_yona_difficulty();
        test_yona_single_hash_value();
        std::cout << "\n✅ ALL YONA HASH GPU UNIT TESTS PASSED SUCCESSFULLY!" << std::endl;
    } catch (const std::exception& e) {
        std::cerr << "\n❌ UNIT TEST FAILED: " << e.what() << std::endl;
        return 1;
    }

    return 0;
}
